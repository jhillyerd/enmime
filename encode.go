package enmime

import (
	"bufio"
	"encoding/base64"
	"errors"
	"io"
	"maps"
	"mime"
	"net/textproto"
	"sort"
	"strings"
	"time"
	_utf8 "unicode/utf8"

	"github.com/jhillyerd/enmime/v2/internal/coding"
	"github.com/jhillyerd/enmime/v2/internal/stringutil"
)

// b64Percent determines the percent of non-ASCII characters enmime will tolerate before switching
// from quoted-printable to base64 encoding.
const b64Percent = 20

// maxLineLen is the maximum length of a line of a message, excluding the CRLF (RFC 5322 section 2.1.1).
const maxLineLen = 998

type transferEncoding byte

const (
	te7Bit transferEncoding = iota
	te8Bit
	teQuoted
	teBase64
	teRaw
)

const (
	base64EncodedLineLen = 76
	base64DecodedLineLen = base64EncodedLineLen * 3 / 4 // this is ok since lineLen is divisible by 4
	linesPerChunk        = 128
	readChunkSize        = base64DecodedLineLen * linesPerChunk
)

var crnl = []byte{'\r', '\n'}

// Encode writes this Part and all its children to the specified writer in MIME format.
func (p *Part) Encode(writer io.Writer) error {
	return p.encode(writer, "")
}

// encode writes this Part and all its children to writer.  boundary is the delimiter of the
// multipart that encloses this Part, or empty if there is none, so that quoted-printable
// encoding can keep it off the start of a line (see coding.WriteQuotedPrintable).
func (p *Part) encode(writer io.Writer, boundary string) error {
	if p.Header == nil {
		p.Header = make(textproto.MIMEHeader)
	}
	if p.ContentReader != nil {
		// When a forced CTE is set to something other than base64, or the content is a
		// `message` type, which does not allow base64, we need the full content in memory to
		// use the standard encode path (not the streaming base64 path).
		forced := p.resolveForcedCTE()
		isMessage := strings.HasPrefix(strings.ToLower(p.ContentType), "message/")
		if forced != teBase64 && (forced != teRaw || isMessage) {
			all, err := io.ReadAll(p.ContentReader)
			// io.ReadAll only treats an unwrapped io.EOF as success.
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			p.Content = all
			p.ContentReader = nil
			// The caller replaced Content, so its charset is the one the caller declared.
			p.convertedCharset = ""
		} else {
			// read some data in order to check whether the content is empty
			p.Content = make([]byte, readChunkSize)
			n, err := p.ContentReader.Read(p.Content)
			if err != nil && !errors.Is(err, io.EOF) {
				return err
			}
			p.Content = p.Content[:n]
		}
	}
	cte := teRaw
	if p.parser == nil || !p.parser.rawContent {
		cte = p.setupMIMEHeaders()
	}
	// Encode this part.
	b := bufio.NewWriter(writer)
	if err := p.encodeHeader(b); err != nil {
		return err
	}
	if p.FirstChild == nil || len(p.Content) > 0 {
		// Empty line closing the header section (RFC 5322 2.1). A part without children emits
		// it even when the body is empty; parts with children get it from the leading CRLF of
		// the boundary marker below.
		if _, err := b.Write(crnl); err != nil {
			return err
		}
	}
	if len(p.Content) > 0 {
		if err := p.encodeContent(b, cte, boundary); err != nil {
			return err
		}
	}
	if p.FirstChild == nil {
		return b.Flush()
	}
	// Encode children.
	endMarker := []byte("\r\n--" + p.Boundary + "--")
	marker := endMarker[:len(endMarker)-2]
	c := p.FirstChild
	for c != nil {
		if _, err := b.Write(marker); err != nil {
			return err
		}
		if _, err := b.Write(crnl); err != nil {
			return err
		}
		if err := c.encode(b, p.Boundary); err != nil {
			return err
		}
		c = c.NextSibling
	}
	if _, err := b.Write(endMarker); err != nil {
		return err
	}
	if _, err := b.Write(crnl); err != nil {
		return err
	}
	return b.Flush()
}

// setupMIMEHeaders determines content transfer encoding, generates a boundary string if required,
// then sets the Content-Type (type, charset, filename, boundary) and Content-Disposition headers.
func (p *Part) setupMIMEHeaders() transferEncoding {
	// Determine content transfer encoding.

	// If we are encoding a part that previously had content-transfer-encoding set, unset it so
	// the correct encoding detection can be done below.
	p.Header.Del(hnContentEncoding)

	cte := te7Bit
	if f := p.resolveForcedCTE(); f != teRaw {
		// An explicit override applies regardless of content length, so the header is always
		// emitted (including 7bit), even when the body is empty.
		cte = f
		switch f {
		case te7Bit:
			p.Header.Set(hnContentEncoding, cte7Bit)
		case te8Bit:
			p.Header.Set(hnContentEncoding, cte8Bit)
		case teBase64:
			p.Header.Set(hnContentEncoding, cteBase64)
		case teQuoted:
			p.Header.Set(hnContentEncoding, cteQuotedPrintable)
		}
	} else if len(p.Content) > 0 {
		// No override: select automatically. RFC 2045: 7bit is assumed if the CTE header is not
		// present, so for auto-detected 7bit (and for empty content) no header is emitted.
		ct := strings.ToLower(p.ContentType)
		if strings.HasPrefix(ct, "message/") ||
			(p.FirstChild == nil && p.ContentReader == nil && strings.HasPrefix(ct, "multipart/")) {
			// RFC 1341: `message` types must have no encoding other than "7bit", "8bit", or
			// "binary". The message header fields are always US-ASCII in any case, and data within
			// the body can still be encoded, in which case the Content-Transfer-Encoding header
			// field in the encapsulated message will reflect this.
			// RFC 2045 6.4 sets the same rule for `multipart` types. A multipart without children
			// holds its body unparsed (see MaxMIMEDepth): it is written as is, boundaries included.
			// Content streamed from a ContentReader is always written as base64, so it keeps
			// the base64 declaration below.
			cte = te8Bit
		} else {
			cte = teBase64
			if p.TextContent() && p.ContentReader == nil {
				cte = p.selectTransferEncoding(p.Content, false)
				if p.Charset == "" {
					p.Charset = utf8
				}
			}
		}
		switch cte {
		case te8Bit:
			p.Header.Set(hnContentEncoding, cte8Bit)
		case teBase64:
			p.Header.Set(hnContentEncoding, cteBase64)
		case teQuoted:
			p.Header.Set(hnContentEncoding, cteQuotedPrintable)
		}
	}

	// Setup headers.
	if p.FirstChild != nil && p.Boundary == "" {
		// Multipart, generate random boundary marker.
		p.Boundary = "enmime-" + stringutil.UUID(p.randSource)
	}
	if p.ContentID != "" {
		p.Header.Set(hnContentID, coding.ToIDHeader(p.ContentID))
	}
	fileName := p.FileName
	switch p.selectTransferEncoding([]byte(p.FileName), true) {
	case teBase64:
		fileName = mime.BEncoding.Encode(utf8, p.FileName)
	case teQuoted:
		fileName = mime.QEncoding.Encode(utf8, p.FileName)
	}

	if p.ContentType != "" {
		// Build content type header.
		param := make(map[string]string)
		maps.Copy(param, p.ContentTypeParams)
		setParamValue(param, hpCharset, p.contentCharset())
		setParamValue(param, hpName, fileName)
		setParamValue(param, hpBoundary, p.Boundary)
		if mt := mime.FormatMediaType(p.ContentType, param); mt != "" {
			p.ContentType = mt
		}
		p.Header.Set(hnContentType, p.ContentType)
	}

	if p.Disposition != "" {
		// Build disposition header.
		param := make(map[string]string)
		setParamValue(param, hpFilename, fileName)
		if !p.FileModDate.IsZero() {
			setParamValue(param, hpModDate, p.FileModDate.UTC().Format(time.RFC822))
		}
		if mt := mime.FormatMediaType(p.Disposition, param); mt != "" {
			p.Disposition = mt
		}
		p.Header.Set(hnContentDisposition, p.Disposition)
	}

	return cte
}

// contentCharset returns the charset to declare for Content.  The parser converts text to UTF-8,
// while Charset still names the charset it was converted from.  Charset is returned if the parser
// did not convert Content, or if the caller has replaced Charset or Content since.
func (p *Part) contentCharset() string {
	if p.convertedCharset == "" || p.Charset != p.convertedCharset || p.ContentReader != nil ||
		!_utf8.Valid(p.Content) {
		return p.Charset
	}
	if strings.EqualFold(p.Charset, utf8) || strings.EqualFold(p.Charset, "utf8") {
		return p.Charset
	}
	if _utf8.RuneCount(p.Content) == len(p.Content) {
		switch strings.ToLower(p.Charset) {
		case "utf-7", "utf7", "utf-16", "utf-16be", "utf-16le", "hz-gb-2312":
			// ASCII bytes can stand for other characters in these charsets.
		default:
			// Content is ASCII only, so the declared charset is still right.
			return p.Charset
		}
	}
	return utf8
}

// encodeHeader writes out a sorted list of headers.
func (p *Part) encodeHeader(b *bufio.Writer) error {
	keys := make([]string, 0, len(p.Header))
	for k := range p.Header {
		keys = append(keys, k)
	}
	rawContent := p.parser != nil && p.parser.rawContent

	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range p.Header[k] {
			encv := v
			if !rawContent {
				switch p.selectTransferEncoding([]byte(v), true) {
				case teBase64:
					encv = mime.BEncoding.Encode(utf8, v)
				case teQuoted:
					encv = mime.QEncoding.Encode(utf8, v)
				}
			}
			// _ used to prevent early wrapping
			wb := stringutil.Wrap(76, k, ":_", encv, "\r\n")
			wb[len(k)+1] = ' '
			if _, err := b.Write(wb); err != nil {
				return err
			}
		}
	}
	return nil
}

// encodeContent writes out the content in the selected encoding.  boundary is the delimiter of
// the enclosing multipart, if any.
func (p *Part) encodeContent(b *bufio.Writer, cte transferEncoding, boundary string) (err error) {
	if p.ContentReader != nil {
		return p.encodeContentFromReader(b)
	}

	if p.parser != nil && p.parser.rawContent {
		cte = teRaw
	}

	switch cte {
	case teBase64:
		enc := base64.StdEncoding
		text := make([]byte, enc.EncodedLen(len(p.Content)))
		enc.Encode(text, p.Content)
		// Wrap lines.
		lineLen := 76
		for len(text) > 0 {
			if lineLen > len(text) {
				lineLen = len(text)
			}
			if _, err = b.Write(text[:lineLen]); err != nil {
				return err
			}
			if _, err := b.Write(crnl); err != nil {
				return err
			}
			text = text[lineLen:]
		}
	case teQuoted:
		err = coding.WriteQuotedPrintable(b, p.Content, boundary)
	default:
		if cte != teRaw && !p.fromParser() && p.TextContent() {
			// RFC 5322 2.3: CR and LF only occur together as CRLF. The quoted-printable and base64 encoders
			// produce that on their own; text written as 7bit or 8bit is copied verbatim, so a
			// bare LF or CR in content supplied by the caller has to be converted here. Parts that
			// came out of the parser are re-encoded as they were parsed.
			err = writeCRLF(b, p.Content)
		} else {
			_, err = b.Write(p.Content)
		}
	}
	return err
}

// fromParser reports whether the part was produced by a Parser rather than constructed by the
// caller (NewPart and the Builder attach the package default parser).
func (p *Part) fromParser() bool {
	return p.parser != nil && p.parser != &defaultParser
}

// writeCRLF writes content with every bare LF and every bare CR turned into CRLF.
func writeCRLF(b *bufio.Writer, content []byte) error {
	start := 0
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c != '\n' && c != '\r' {
			continue
		}
		if c == '\r' && i+1 < len(content) && content[i+1] == '\n' {
			i++ // already CRLF
			continue
		}
		if _, err := b.Write(content[start:i]); err != nil {
			return err
		}
		if _, err := b.Write(crnl); err != nil {
			return err
		}
		start = i + 1
	}
	_, err := b.Write(content[start:])
	return err
}

// encodeContentFromReader writes out the content read from the reader using base64 encoding.
func (p *Part) encodeContentFromReader(b *bufio.Writer) error {
	text := make([]byte, base64EncodedLineLen) // a single base64 encoded line
	enc := base64.StdEncoding

	chunk := make([]byte, readChunkSize) // contains a whole number of lines
	copy(chunk, p.Content)               // copy the data of the initial read that was issued by `Encode`
	n := len(p.Content)

	for {
		// call read until we get a full chunk / error
		for n < len(chunk) {
			c, err := p.ContentReader.Read(chunk[n:])
			n += c
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return err
			}
		}

		for i := 0; i < n; i += base64DecodedLineLen {
			size := min(n-i, base64DecodedLineLen)

			enc.Encode(text, chunk[i:i+size])
			if _, err := b.Write(text[:enc.EncodedLen(size)]); err != nil {
				return err
			}
			if _, err := b.Write(crnl); err != nil {
				return err
			}
		}

		if n < len(chunk) {
			break
		}

		n = 0
	}

	return nil
}

// resolveForcedCTE maps the ContentTransferEncoding field to an internal transferEncoding
// value. Returns teRaw (sentinel for "not set / unrecognised") when the field is empty or
// contains an unrecognised value.
func (p *Part) resolveForcedCTE() transferEncoding {
	switch strings.ToLower(p.ContentTransferEncoding) {
	case cte7Bit:
		return te7Bit
	case cte8Bit:
		return te8Bit
	case cteQuotedPrintable:
		return teQuoted
	case cteBase64:
		return teBase64
	default:
		return teRaw // sentinel: no override
	}
}

// selectTransferEncoding scans content for non-ASCII characters and selects 'b' or 'q' encoding.
// Content with lines longer than RFC 5322 allows is 'q' encoded, so that its lines are wrapped.
func (p *Part) selectTransferEncoding(content []byte, quoteLineBreaks bool) transferEncoding {
	if len(content) == 0 {
		return te7Bit
	}

	if p.encoder != nil && p.encoder.forceQuotedPrintableCteOption {
		return teQuoted
	}

	// Binary chars remaining before we choose b64 encoding.
	threshold := b64Percent * len(content) / 100
	bincount := 0
	lineLen := 0
	longLine := false
	for _, b := range content {
		if (b < ' ' || '~' < b) && b != '\t' {
			if !quoteLineBreaks && (b == '\r' || b == '\n') {
				lineLen = 0
				continue
			}
			bincount++
			if bincount >= threshold {
				return teBase64
			}
		}
		lineLen++
		if lineLen > maxLineLen {
			longLine = true
		}
	}
	if bincount == 0 && (quoteLineBreaks || !longLine) {
		return te7Bit
	}
	return teQuoted
}

// setParamValue will ignore empty values
func setParamValue(p map[string]string, k, v string) {
	if v != "" {
		p[k] = v
	}
}
