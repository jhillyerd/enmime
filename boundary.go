package enmime

import (
	"bufio"
	"bytes"
	stderrors "errors"
	"io"
	"strings"
	"unicode"

	"github.com/pkg/errors"
)

// This constant needs to be at least 76 for this package to work correctly.  This is because
// \r\n--separator_of_len_70- would fill the buffer and it wouldn't be safe to consume a single byte
// from it.
const peekBufferSize = 4096

var errNoBoundaryTerminator = stderrors.New("expected boundary not present")

type boundaryReader struct {
	finished    bool          // No parts remain when finished
	partsRead   int           // Number of parts read thus far
	atPartStart bool          // Whether the current part is at its beginning
	r           *bufio.Reader // Source reader
	nlPrefix    []byte        // NL + MIME boundary prefix
	prefix      []byte        // MIME boundary prefix
	final       []byte        // Final boundary prefix
	buffer      *bytes.Buffer // Content waiting to be read
	unbounded   bool          // Flag to throw errNoBoundaryTerminator
	// atEnd is set once the current part has ended, at its boundary or at the
	// end of the source: Read then returns io.EOF without asking the source
	// again, until Next moves to the next part. bufio.Reader does not keep an
	// io.EOF, so with nested multiparts each level would otherwise ask the
	// level below twice per call (Peek, then ReadByte), 2^depth reads.
	atEnd bool
}

// newBoundaryReader returns an initialized boundaryReader
func newBoundaryReader(reader *bufio.Reader, boundary string) *boundaryReader {
	fullBoundary := []byte("\n--" + boundary + "--")
	return &boundaryReader{
		r:        reader,
		nlPrefix: fullBoundary[:len(fullBoundary)-2],
		prefix:   fullBoundary[1 : len(fullBoundary)-2],
		final:    fullBoundary[1:],
		buffer:   new(bytes.Buffer),
	}
}

// Read returns a buffer containing the content up until boundary
//
//	Excerpt from io package on io.Reader implementations:
//
//	  type Reader interface {
//	     Read(p []byte) (n int, err error)
//	  }
//
//	  Read reads up to len(p) bytes into p. It returns the number of
//	  bytes read (0 <= n <= len(p)) and any error encountered. Even
//	  if Read returns n < len(p), it may use all of p as scratch space
//	  during the call. If some data is available but not len(p) bytes,
//	  Read conventionally returns what is available instead of waiting
//	  for more.
//
//	  When Read encounters an error or end-of-file condition after
//	  successfully reading n > 0 bytes, it returns the number of bytes
//	  read. It may return the (non-nil) error from the same call or
//	  return the error (and n == 0) from a subsequent call. An instance
//	  of this general case is that a Reader returning a non-zero number
//	  of bytes at the end of the input stream may return either err == EOF
//	  or err == nil. The next Read should return 0, EOF.
//
//	  Callers should always process the n > 0 bytes returned before
//	  considering the error err. Doing so correctly handles I/O errors
//	  that happen after reading some bytes and also both of the allowed
//	  EOF behaviors.
func (b *boundaryReader) Read(dest []byte) (n int, err error) {
	if b.buffer.Len() >= len(dest) {
		// This read request can be satisfied entirely by the buffer.
		n, err = b.buffer.Read(dest)
		if b.atPartStart && n > 0 {
			b.atPartStart = false
		}

		return n, err
	}
	if b.atEnd {
		n, _ = b.buffer.Read(dest)
		return n, io.EOF
	}

	for remaining := len(dest); remaining > 0; remaining-- {
		var cs []byte
		cs, err = b.r.Peek(1)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, errors.WithStack(err)
		}
		// Ensure that we can switch on the first byte of 'cs' without panic.
		if len(cs) > 0 {
			if !b.atPartStart && cs[0] != '\r' && cs[0] != '\n' {
				cs, _ = b.r.Peek(min(b.r.Buffered(), remaining))
				if i := bytes.IndexByte(cs, '\r'); i >= 0 {
					cs = cs[:i]
				}
				if i := bytes.IndexByte(cs, '\n'); i >= 0 {
					cs = cs[:i]
				}
				_, _ = b.buffer.Write(cs)
				_, _ = b.r.Discard(len(cs))
				remaining -= len(cs) - 1
				continue
			}

			padding := 1
			check := false

			switch cs[0] {
			// Check for carriage return as potential CRLF boundary prefix.
			case '\r':
				padding = 2
				check = true
			// Check for line feed as potential LF boundary prefix.
			case '\n':
				check = true

			default:
				if b.atPartStart {
					// If we're at the very beginning of the part (even before the headers),
					// check to see if there's a delimiter that immediately follows.
					padding = 0
					check = true
				}
			}

			if check {
				var peek []byte
				// Peek one byte past the closing "--" as well, so isTerminator
				// can tell "--BOUNDARY--" from "--BOUNDARY--suffix".
				peek, err = b.r.Peek(len(b.nlPrefix) + padding + 2)
				switch {
				case err == nil:
					// A lone CR is not a line break (RFC 2046 §5.1.1 requires CRLF), so
					// the bytes after it cannot begin a delimiter.
					if padding == 2 && peek[1] != '\n' {
						break
					}
					// Check the whitespace at the head of the peek to avoid checking for a boundary early.
					if bytes.HasPrefix(peek, []byte("\n\n")) ||
						bytes.HasPrefix(peek, []byte("\n\r")) ||
						bytes.HasPrefix(peek, []byte("\r\n\r")) ||
						bytes.HasPrefix(peek, []byte("\r\n\n")) {
						break
					}
					// Check the peek buffer for a boundary delimiter or terminator.
					if b.isDelimiter(peek[padding:]) || b.isTerminator(peek[padding:]) {
						// We have found our boundary terminator, lets write out the final bytes
						// and return io.EOF to indicate that this section read is complete.
						b.atEnd = true
						n, err = b.buffer.Read(dest)
						switch err {
						case nil, io.EOF:
							return n, io.EOF
						default:
							return 0, errors.WithStack(err)
						}
					}
				case errors.Is(err, io.EOF):
					// Peek returns the bytes that remain even when there
					// are fewer than requested: a delimiter or terminator
					// at the very end of the input (with no byte after
					// the closing "--") still ends the part.
					if len(peek) > padding && (padding != 2 || (len(peek) > 1 && peek[1] == '\n')) &&
						(b.isDelimiter(peek[padding:]) || b.isTerminator(peek[padding:])) {
						b.atEnd = true
						n, err = b.buffer.Read(dest)
						switch err {
						case nil, io.EOF:
							return n, io.EOF
						default:
							return 0, errors.WithStack(err)
						}
					}
					// We have reached the end without finding a boundary,
					// so we flag the boundary reader to add an error to
					// the errors slice and write what we have to the buffer.
					b.unbounded = true
				default:
					continue
				}
			}
		}

		var next byte
		next, err = b.r.ReadByte()
		if err != nil {
			// EOF is not fatal, it just means that we have drained the reader.
			if errors.Is(err, io.EOF) {
				b.atEnd = true
				break
			}

			return 0, errors.WithStack(err)
		}

		if err = b.buffer.WriteByte(next); err != nil {
			return 0, errors.WithStack(err)
		}
		// Only the first byte of a part can begin a delimiter without a preceding
		// line break; once it has been consumed, every later check is anchored
		// to a line break above.
		b.atPartStart = false
	}

	// Read the contents of the buffer into the destination slice.
	return b.buffer.Read(dest)
}

// Next moves over the boundary to the next part, returns true if there is another part to be read.
func (b *boundaryReader) Next() (bool, error) {
	if b.finished {
		return false, nil
	}
	if b.partsRead > 0 {
		// Exhaust the current part to prevent errors when moving to the next part.
		_, _ = io.Copy(io.Discard, b)
	}
	for {
		var line []byte
		var err error
		for {
			// Read whole line, handle extra long lines in cycle
			var segment []byte
			segment, err = b.r.ReadSlice('\n')
			if line == nil {
				line = segment
			} else {
				line = append(line, segment...)
			}

			if err == nil || errors.Is(err, io.EOF) {
				break
			} else if !errors.Is(err, bufio.ErrBufferFull) || len(segment) == 0 {
				return false, errors.WithStack(err)
			}
		}

		if len(line) > 0 && (line[0] == '\r' || line[0] == '\n') {
			// Blank line
			continue
		}
		if b.isTerminator(line) {
			b.finished = true
			return false, nil
		}
		if !errors.Is(err, io.EOF) && b.isDelimiter(line) {
			// Start of a new part.
			b.partsRead++
			b.atPartStart = true
			b.atEnd = false
			return true, nil
		}
		if errors.Is(err, io.EOF) {
			// Intentionally not wrapping with stack.
			return false, io.EOF
		}
		if b.partsRead == 0 {
			// The first part didn't find the starting delimiter, burn off any preamble in front of
			// the boundary.
			continue
		}
		b.finished = true
		return false, errors.Wrapf(errNoBoundaryTerminator, "expecting boundary %q, got %q", string(b.prefix), string(line))
	}
}

// isDelimiter returns true for --BOUNDARY\r\n but not --BOUNDARY--. buf must
// begin at the start of a line: RFC 2046 §5.1.1 recognizes a delimiter only
// there, and searching further into the line would split a part at text that
// merely mentions the boundary, where other MIME parsers do not.
func (b *boundaryReader) isDelimiter(buf []byte) bool {
	if !bytes.HasPrefix(buf, b.prefix) {
		return false
	}

	// Fast forward to the end of the boundary prefix.
	buf = buf[len(b.prefix):]
	return len(buf) > 0 && unicode.IsSpace(rune(buf[0]))
}

// isTerminator returns true for --BOUNDARY-- followed by transport
// padding and a line break (RFC 2046 section 5.1.1). Trailing
// punctuation that cannot occur in a boundary, such as the ">" some
// senders append, is also accepted. But a line such as
// --BOUNDARY--suffix, where a boundary character follows the closing
// "--", is body text that merely starts with the closing delimiter,
// not the terminator. As with isDelimiter, buf must begin at the start
// of a line.
func (b *boundaryReader) isTerminator(buf []byte) bool {
	if !bytes.HasPrefix(buf, b.final) {
		return false
	}
	buf = buf[len(b.final):]
	if len(buf) == 0 {
		return true
	}
	// bchars from RFC 2046 section 5.1.1: the characters a boundary
	// itself may contain, so one of them here extends the token.
	c := buf[0]
	return (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') &&
		strings.IndexByte("'()+_,-./:=?", c) < 0
}
