package enmime

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/pkg/errors"
)

func TestBoundaryReader(t *testing.T) {
	var ttable = []struct {
		input, boundary, want string
	}{
		{
			input:    "good\r\n--STOPHERE\r\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\r\n--STOPHERE\t\r\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\r\n--STOPHERE \t\r\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\r\n--STOPHERE--\t \r\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\r\n--STOPHEREA\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\n--STOPHEREA",
		},
		{
			input:    "good\r\n--STOPHERE-A\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\n--STOPHERE-A",
		},
		{
			input:    "good\n--STOPHERE\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\n--STOPHERE--\nafter",
			boundary: "STOPHERE",
			want:     "good",
		},
		{
			input:    "good\n--STOPHEREA\n--STOPHERE--\nafter",
			boundary: "STOPHERE",
			want:     "good\n--STOPHEREA",
		},
		{
			input:    "good\n--STOPHERE-A\n--STOPHERE--\nafter",
			boundary: "STOPHERE",
			want:     "good\n--STOPHERE-A",
		},
		// RFC 2046 5.1.1: a delimiter is only recognized at the start of a line.
		{
			input:    "good\r\n --STOPHERE\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\n --STOPHERE",
		},
		{
			input:    "good\r\nx--STOPHERE\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\nx--STOPHERE",
		},
		{
			input:    "good\n --STOPHERE\n--STOPHERE--\nafter",
			boundary: "STOPHERE",
			want:     "good\n --STOPHERE",
		},
		{
			input:    "good\rx--STOPHERE \r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\rx--STOPHERE ",
		},
		{
			input:    "good\r\n --STOPHERE--\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\n --STOPHERE--",
		},
		{
			// Only transport padding may follow the closing "--": a line
			// such as "--STOPHERE--suffix" is body text, not a terminator.
			input:    "good\r\n--STOPHERE--suffix\r\nmore\r\n--STOPHERE--\r\nafter",
			boundary: "STOPHERE",
			want:     "good\r\n--STOPHERE--suffix\r\nmore",
		},
		{
			input:    "good\n--STOPHERE---\nmore\n--STOPHERE--\nafter",
			boundary: "STOPHERE",
			want:     "good\n--STOPHERE---\nmore",
		},
	}

	for _, tt := range ttable {
		ir := bufio.NewReader(strings.NewReader(tt.input))
		br := newBoundaryReader(ir, tt.boundary)
		output, err := io.ReadAll(br)
		if err != nil {
			t.Fatalf("Got error: %v\ninput: %q", err, tt.input)
		}

		// Test the buffered data is correct
		got := string(output)
		if got != tt.want {
			t.Errorf("boundaryReader input: %q\ngot: %q, want: %q", tt.input, got, tt.want)
		}

		// Test the data remaining in reader is correct
		rest, err := io.ReadAll(ir)
		if err != nil {
			t.Fatal(err)
		}
		got = string(rest)
		want := tt.input[len(tt.want):]
		if got != want {
			t.Errorf("Rest of reader:\ngot: %q, want: %q", got, want)
		}
	}
}

func TestBoundaryReaderBuffer(t *testing.T) {
	// Check that Read() can serve accurately from its buffer
	input := "good\r\n--STOPHERE\r\nafter"
	boundary := "STOPHERE"
	want := []byte("good")

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)

	d := make([]byte, 1)
	for i, wc := range want {
		n, err := br.Read(d)
		if err != nil {
			t.Fatal("Unexepcted error:", err)
		}
		if n != 1 {
			t.Error("Got", n, "bytes, want 1")
		}
		if d[0] != wc {
			t.Errorf("Got byte[%v] == %v, want: %v", i, d[0], wc)
		}
	}
	_, err := br.Read(d)
	if err != io.EOF {
		t.Error("Got", err, "wanted: EOF")
	}
}

func TestBoundaryReaderEOF(t *testing.T) {
	// Confirm we get an EOF at end
	input := "good\r\n--STOPHERE\r\nafter"
	boundary := "STOPHERE"
	want := "good"

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)
	output, err := io.ReadAll(br)
	if err != nil {
		t.Fatal(err)
	}

	got := string(output)
	if got != want {
		t.Fatal("got:", got, "want:", want)
	}

	buf := make([]byte, 256)
	n, err := br.Read(buf)
	if err != io.EOF {
		t.Error("got:", err, "want: EOF")
	}
	if n != 0 {
		t.Error("read ", n, "bytes, want: 0")
	}
}

func TestBoundaryReaderParts(t *testing.T) {
	var ttable = []struct {
		input    string
		boundary string
		parts    []string
	}{
		{
			input:    "preamble\r\n--STOP\r\npart1\r\n--STOP\r\npart2\r\n--STOP--\r\n",
			boundary: "STOP",
			parts:    []string{"part1", "part2"},
		},
		{
			input:    "preamble\r\n--STOP \t\r\npart1\r\n--STOP\t \r\npart2\r\n--STOP-- \t\r\n",
			boundary: "STOP",
			parts:    []string{"part1", "part2"},
		},
		{
			input:    "\npreamble\n--STOP\npart1\n--STOP\npart2\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"part1", "part2"},
		},
		{
			input:    "\n--STOP\npart1\n--STOP\npart2\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"part1", "part2"},
		},
		{
			input:    "--STOP\npart1\n--STOP\npart2\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"part1", "part2"},
		},
		{
			input:    "--STOP\npart1\n--STOP\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"part1", ""},
		},
		{
			input:    "--STOP\n--STOP\npart2\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"", "part2"},
		},
		{
			input:    "--STOP\n--STOP\n--STOP--\n",
			boundary: "STOP",
			parts:    []string{"", ""},
		},
		// RFC 2046 5.1.1: a delimiter is only recognized at the start of a line,
		// in the preamble, between parts, and at the start of a part.
		{
			input:    "preamble --STOP here\r\n--STOP\r\npart1\r\n--STOP--\r\n",
			boundary: "STOP",
			parts:    []string{"part1"},
		},
		{
			input:    "--STOP\r\npart1\r\n --STOP\r\npart2\r\n--STOP--\r\n",
			boundary: "STOP",
			parts:    []string{"part1\r\n --STOP\r\npart2"},
		},
		{
			input:    "--STOP\r\nhello x --STOP \r\nmore\r\n--STOP--\r\n",
			boundary: "STOP",
			parts:    []string{"hello x --STOP \r\nmore"},
		},
		{
			input:    "--STOP\r\npart1\r\nx --STOP-- y\r\n--STOP\r\npart2\r\n--STOP--\r\n",
			boundary: "STOP",
			parts:    []string{"part1\r\nx --STOP-- y", "part2"},
		},
	}

	for _, tt := range ttable {
		ir := bufio.NewReader(strings.NewReader(tt.input))
		br := newBoundaryReader(ir, tt.boundary)

		for i, want := range tt.parts {
			next, err := br.Next()
			if err != nil {
				t.Fatalf("Error %q on part %v, input %q", err, i, tt.input)
			}
			if !next {
				t.Fatal("Next() = false, want: true")
			}
			output, err := io.ReadAll(br)
			if err != nil {
				t.Fatal(err)
			}

			got := string(output)
			if got != want {
				t.Errorf("boundaryReader input: %q\ngot: %q, want: %q", tt.input, got, want)
			}
		}

		next, err := br.Next()
		if err != nil {
			t.Fatal(err)
		}
		if next {
			t.Fatal("Next() = true, want: false")
		}

		// How does it handle being called a second time?
		next, err = br.Next()
		if err != nil {
			t.Fatal(err)
		}
		if next {
			t.Fatal("Next() = true, want: false")
		}
	}
}

// TestBoundaryReaderPartStartWindow checks that the start-of-part delimiter
// check applies to the first byte of the part only: once that byte has been
// consumed, a boundary mentioned mid-line within the same Read must not end the
// part, whatever the size of the destination buffer.
func TestBoundaryReaderPartStartWindow(t *testing.T) {
	input := "--STOP\r\nabc --STOP \r\n--STOP--\r\n"
	want := "abc --STOP "
	for _, size := range []int{1, 2, 3, 4, 8, 64} {
		ir := bufio.NewReader(strings.NewReader(input))
		br := newBoundaryReader(ir, "STOP")
		next, err := br.Next()
		if err != nil || !next {
			t.Fatalf("Next() = %v, %v, want true, nil", next, err)
		}
		var got []byte
		dest := make([]byte, size)
		for {
			n, err := br.Read(dest)
			got = append(got, dest[:n]...)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("Read() error with buffer size %d: %v", size, err)
			}
		}
		if string(got) != want {
			t.Errorf("buffer size %d: got %q, want %q", size, got, want)
		}
	}
}

func TestBoundaryReaderPartialRead(t *testing.T) {
	// Make sure Next() still works after a partial read
	input := "\r\n--STOPHERE\r\n1111\r\n--STOPHERE\r\n2222\r\n--STOPHERE\r\n"
	boundary := "STOPHERE"
	wants := []string{"11", "2222"}

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)

	for i, want := range wants {
		next, err := br.Next()
		if err != nil {
			t.Fatalf("Error %q on part %v, input %q", err, i, input)
		}
		if !next {
			t.Fatal("Next() = false, want: true")
		}

		// Build a buffer the size of our wanted string
		b := make([]byte, len(want))
		count, err := br.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		if count != len(want) {
			t.Errorf("Read() size = %v, wanted %v", count, len(want))
		}

		got := string(b[:count])
		if got != want {
			t.Errorf("boundaryReader got: %q, want: %q", got, want)
		}
	}
}

func TestBoundaryReaderNoMatch(t *testing.T) {
	input := "\r\n--STOPHERE\r\n1111\r\n--STOPHERE\r\n2222\r\n--STOPHERE\r\n"
	boundary := "NOMATCH"

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)

	next, err := br.Next()
	if err != io.EOF {
		t.Fatalf("err = %v, want: io.EOF", err)
	}
	if next {
		t.Fatalf("Next() = true, want: false")
	}
}

func TestBoundaryReaderNoTerminator(t *testing.T) {
	input := "preamble\r\n--STOPHERE\r\n1111\r\n"
	boundary := "STOPHERE"

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)

	// First part should not error
	next, err := br.Next()
	if err != nil {
		t.Fatalf("Error %q on first part, input %q", err, input)
	}
	if !next {
		t.Fatal("Next() = false, want: true")
	}

	// There is no second part should, error should be EOF.
	want := "EOF"
	next, err = br.Next()
	if err == nil {
		t.Fatal("Error was nil, wanted:", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want: %v", err, want)
	}
	if next {
		t.Fatalf("Next() = true, want: false")
	}
}

func TestBoundaryReaderBufferBoundaryAbut(t *testing.T) {
	// Verify operation when the boundary string abuts the end of the peek buffer
	prefix := []byte("preamble\r\n--STOPHERE\r\n")
	peekSuffix := []byte("\r\n--STOPHERE")
	afterPeek := []byte("\r\nanother part\r\n--STOPHERE--")
	buf := make([]byte, 0, len(prefix)+peekBufferSize+len(afterPeek))
	boundary := "STOPHERE"

	// Setup buffer
	buf = append(buf, prefix...)
	padding := peekBufferSize - len(peekSuffix)
	for range padding {
		buf = append(buf, 'x')
	}
	buf = append(buf, peekSuffix...)
	buf = append(buf, afterPeek...)

	// Attempt to read
	ir := bufio.NewReader(bytes.NewBuffer(buf))
	br := newBoundaryReader(ir, boundary)

	// Skip preamble, first part should not error
	next, err := br.Next()
	if err != nil {
		t.Fatalf("Error %q on first part", err)
	}
	if !next {
		t.Fatal("Next() = false, want: true")
	}
	output, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("Got error: %v", err)
	}
	if len(output) != padding {
		t.Errorf("len(output) == %v, want %v", len(output), padding)
	}

	// Second part should not error
	next, err = br.Next()
	if err != nil {
		t.Fatalf("Error %q on second part", err)
	}
	if !next {
		t.Fatal("Next() = false, want: true")
	}
	output, err = io.ReadAll(br)
	if err != nil {
		t.Fatalf("Got error: %v", err)
	}
	want := "another part"
	got := string(output)
	if got != want {
		t.Errorf("ReadAll() got: %q, want: %q", got, want)
	}
}

func TestBoundaryReaderBufferBoundaryCross(t *testing.T) {
	// Verify operation when the boundary string does not fit in the peek buffer
	prefix := []byte("preamble\r\n--STOPHERE\r\n")
	peekSuffix := []byte("\r\n--STOP")
	afterPeek := []byte("HERE\r\nanother part\r\n--STOPHERE--")
	buf := make([]byte, 0, len(prefix)+peekBufferSize+len(afterPeek))
	boundary := "STOPHERE"

	// Setup buffer
	buf = append(buf, prefix...)
	padding := peekBufferSize - len(peekSuffix)
	for range padding {
		buf = append(buf, 'x')
	}
	buf = append(buf, peekSuffix...)
	buf = append(buf, afterPeek...)

	// Attempt to read
	ir := bufio.NewReader(bytes.NewBuffer(buf))
	br := newBoundaryReader(ir, boundary)

	// Skip preamble, first part should not error
	next, err := br.Next()
	if err != nil {
		t.Fatalf("Error %q on first part", err)
	}
	if !next {
		t.Fatal("Next() = false, want: true")
	}
	output, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("Got error: %v", err)
	}
	if len(output) != padding {
		t.Errorf("len(output) == %v, want %v", len(output), padding)
	}

	// Second part should not error
	next, err = br.Next()
	if err != nil {
		t.Fatalf("Error %q on second part", err)
	}
	if !next {
		t.Fatal("Next() = false, want: true")
	}
	output, err = io.ReadAll(br)
	if err != nil {
		t.Fatalf("Got error: %v", err)
	}
	want := "another part"
	got := string(output)
	if got != want {
		t.Errorf("ReadAll() got: %q, want: %q", got, want)
	}
}

func TestBoundaryReaderBulkRead(t *testing.T) {
	const boundary = "STOP"
	for _, sourceSize := range []int{32, peekBufferSize} {
		for _, destSize := range []int{1, 7, 511, peekBufferSize, 2*peekBufferSize + 1} {
			for split := 1; split < len("\r\n--STOP--"); split++ {
				name := strconv.Itoa(sourceSize) + "/" + strconv.Itoa(destSize) + "/" + strconv.Itoa(split)
				t.Run(name, func(t *testing.T) {
					prefix := "--STOP\r\n"
					body := strings.Repeat("x", 3*sourceSize-len(prefix)-split)
					mixed := strings.Repeat("y", 2*sourceSize+1) +
						"\r--STOP\r\n --STOP\n--STOPx\r\n\r\n\n\r\r\nend"
					input := prefix + body + "\r\n--STOP\r\n--STOP\r\n" + mixed +
						"\n--STOP--\r\nepilogue"
					ir := bufio.NewReaderSize(strings.NewReader(input), sourceSize)
					br := newBoundaryReader(ir, boundary)
					for part, want := range []string{body, "", mixed} {
						next, err := br.Next()
						if err != nil || !next {
							t.Fatalf("part %d: Next() = %v, %v", part, next, err)
						}
						var got bytes.Buffer
						dest := make([]byte, destSize)
						for {
							n, err := br.Read(dest)
							got.Write(dest[:n])
							if err == io.EOF {
								break
							}
							if err != nil || n == 0 {
								t.Fatalf("Read() = %d, %v", n, err)
							}
						}
						if got.String() != want {
							t.Fatalf("part %d: content differs: got %d bytes, want %d", part, got.Len(), len(want))
						}
						if !br.atEnd || br.atPartStart != (want == "") || br.unbounded {
							t.Fatalf("part %d: unexpected reader state: %+v", part, br)
						}
					}
					if next, err := br.Next(); next || err != nil {
						t.Fatalf("Next() = %v, %v, want false, nil", next, err)
					}
					rest, err := io.ReadAll(ir)
					if err != nil || string(rest) != "epilogue" {
						t.Fatalf("remaining input = %q, %v", rest, err)
					}
				})
			}
		}
	}
}

func TestBoundaryReaderReadErrors(t *testing.T) {
	// Destination byte slice is shorter than buffer length
	dest := make([]byte, 1)
	br := &boundaryReader{
		buffer:      bytes.NewBuffer([]byte{'1', '2', '3'}),
		atPartStart: true,
	}
	n, err := br.Read(dest)
	if n != 1 {
		t.Fatal("Read() did not read bytes equal to len(dest), failed")
	}
	if err != nil {
		t.Fatal("Read() should not have returned an error, failed")
	}
	if br.atPartStart {
		t.Fatal("Read() of non-zero length should have unset atStartPart boolean")
	}

	// Using bufio.Reader with a 0 length buffer will cause
	// Peek method to return a non io.EOF error.
	dest = make([]byte, 10)
	br.r = &bufio.Reader{}
	n, err = br.Read(dest)
	if n != 0 {
		t.Fatal("Read() should not have read any bytes, failed")
	}
	if errors.Cause(err) != bufio.ErrBufferFull {
		t.Fatal("Read() should have returned bufio.ErrBufferFull error, failed")
	}
	// Next method to return a non io.EOF error.
	next, err := br.Next()
	if next {
		t.Fatal("Next() should have returned false, failed")
	}
	if errors.Cause(err) != bufio.ErrBufferFull {
		t.Fatal("Read() should have returned bufio.ErrBufferFull error, failed")
	}
}

// TestBoundaryReaderLongLine checks that boundaryReader can read lines longer than the `peekBufferSize`.
func TestBoundaryReaderLongLine(t *testing.T) {
	data := bytes.Repeat([]byte{1}, 7*1024)
	data[6*1024] = '\n'

	br := &boundaryReader{
		r: bufio.NewReader(bytes.NewReader(data)),
	}

	next, err := br.Next()
	if next {
		t.Fatal("Next() should have returned false, failed")
	}
	if err != nil {
		t.Fatal("Next() should have returned no error, failed")
	}
}

// TestReadLenNotCap checks that the `boundaryReader` `io.Reader` implementation fills the provided
// slice based on its length (as per the `io.Reader` documentation), and not its capacity.
func TestReadLenNotCap(t *testing.T) {
	t.Parallel()

	input := "--STOP\nabcdefghijklm\n--STOP\nnopqrstuvwxyz\n--STOP--\n"
	boundary := "STOP"
	parts := []string{"abcdefghijklm", "nopqrstuvwxyz"}

	ir := bufio.NewReader(strings.NewReader(input))
	br := newBoundaryReader(ir, boundary)

	for i, want := range parts {
		next, err := br.Next()
		if err != nil {
			t.Fatalf("Error %q on part %v, input %q", err, i, input)
		}
		if !next {
			t.Fatal("Next() = false, want: true")
		}

		var out []byte
		b := make([]byte, 6, 20) // Ensure the capacity is greater than the length.
		maxb := len(b)
		var c int
		for err == nil {
			c, err = br.Read(b)
			if c > maxb {
				t.Errorf("Per the docuemtation for io.Reader, should not have read more than %d bytes, but read %d", maxb, c)
			}

			out = append(out, b[0:c]...)
		}

		if err != io.EOF {
			t.Errorf("Expected %v, but got: %+v", io.EOF, err)
		}

		if want != string(out) {
			t.Errorf("Expected part to be read as %q, but got %q", want, out)
		}
	}
}

func BenchmarkBoundaryReader(b *testing.B) {
	const (
		input    = "content\r\n--BOUNDARY\r\n"
		boundary = "BOUNDARY"
	)

	var err error
	for i := 0; i < b.N; i++ {
		ir := bufio.NewReader(strings.NewReader(input))
		br := newBoundaryReader(ir, boundary)
		_, err = io.Copy(io.Discard, br)
		if err != nil {
			b.Fatalf("Failed to read content: %+v", err)
		}
	}
}

// countingReader counts the Read calls that reach the reader below it.
type countingReader struct {
	r     io.Reader
	calls *int
}

func (c countingReader) Read(p []byte) (int, error) {
	*c.calls++
	return c.r.Read(p)
}

// nestedBoundaryReaders stacks depth boundaryReaders the way parseParts does,
// each reading through a bufio.Reader from the one below, and returns the
// top one. Only the outermost boundary, b0, appears in input: every level
// above it ends without its own boundary. calls counts the reads between the
// levels.
func nestedBoundaryReaders(t *testing.T, input string, depth int, calls *int) *boundaryReader {
	t.Helper()
	var r io.Reader = strings.NewReader(input)
	var br *boundaryReader
	for i := 0; i < depth; i++ {
		br = newBoundaryReader(bufio.NewReader(countingReader{r, calls}), "b"+strconv.Itoa(i))
		if i == 0 {
			if next, err := br.Next(); !next || err != nil {
				t.Fatalf("Next() = %v, %v", next, err)
			}
		}
		r = br
	}
	return br
}

// TestBoundaryReaderEOFIsSticky checks that a boundaryReader that has seen
// io.EOF, from its boundary or from the reader below, does not ask the reader
// below again. bufio.Reader does not keep an io.EOF, so each level of nested
// multiparts would otherwise ask the level below twice per call (Peek, then
// ReadByte): 2^depth reads when the levels end without their own boundary.
func TestBoundaryReaderEOFIsSticky(t *testing.T) {
	for _, input := range []string{
		"--b0\r\ncontent\r\n--b0--\r\n", // the outermost boundary ends the levels above
		"--b0\r\ncontent",               // the end of the input does
	} {
		reads := func(depth int) int {
			calls := 0
			top := nestedBoundaryReaders(t, input, depth, &calls)
			got, err := io.ReadAll(top)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != "content" {
				t.Fatalf("got %q, want %q", got, "content")
			}
			// Callers read again after io.EOF: Next drains the part, and
			// bufio.Reader refills.
			for range 3 {
				if n, err := top.Read(make([]byte, 10)); n != 0 || err != io.EOF {
					t.Fatalf("Read after EOF = %d, %v; want 0, io.EOF", n, err)
				}
			}
			return calls
		}
		r8, r16 := reads(8), reads(16)
		if r16 > 2*r8+16 {
			t.Errorf("%q: %d reads at depth 8, %d at depth 16: want linear growth", input, r8, r16)
		}
	}
}

type wrappedEOFReader struct {
	data string
}

func (r *wrappedEOFReader) Read(p []byte) (int, error) {
	n := copy(p, r.data)
	r.data = r.data[n:]
	if r.data == "" {
		return n, fmt.Errorf("source closed: %w", io.EOF)
	}
	return n, nil
}

func TestBoundaryReaderWrappedEOFEndsPart(t *testing.T) {
	br := newBoundaryReader(bufio.NewReader(&wrappedEOFReader{data: "--b0\r\nunterminated\r\nmore"}), "b0")

	next, err := br.Next()
	if err != nil || !next {
		t.Fatalf("Next() = %v, %v; want true, nil", next, err)
	}
	got, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("ReadAll() error: %v", err)
	}
	if string(got) != "unterminated\r\nmore" {
		t.Errorf("got %q, want %q", got, "unterminated\r\nmore")
	}
	if !br.unbounded {
		t.Error("unbounded = false, want true")
	}
}

func TestBoundaryReaderWrappedEOFWithoutDelimiter(t *testing.T) {
	br := newBoundaryReader(bufio.NewReader(&wrappedEOFReader{data: "no delimiter here"}), "b0")

	next, err := br.Next()
	if next {
		t.Error("Next() = true, want false")
	}
	if err != io.EOF {
		t.Errorf("Next() error = %v, want io.EOF", err)
	}
}
