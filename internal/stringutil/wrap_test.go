package stringutil_test

import (
	"mime"
	"strings"
	"testing"

	"github.com/jhillyerd/enmime/v2/internal/stringutil"
)

func TestWrapEmpty(t *testing.T) {
	b := stringutil.Wrap(80, "")
	got := string(b)

	if got != "" {
		t.Errorf(`got: %q, want: ""`, got)
	}
}

func TestWrapIdentityShort(t *testing.T) {
	want := "short string"
	b := stringutil.Wrap(15, want)
	got := string(b)

	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}
}

func TestWrapFoldsLongWordAtTheLimit(t *testing.T) {
	input := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" // 46 chars, no space
	want := "aaaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n aaaa\r\n a"
	b := stringutil.Wrap(5, input)
	got := string(b)

	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}
}

func TestWrapDoesNotFoldAfterTerminator(t *testing.T) {
	// 65 letters plus "Subject:_" is 74 bytes, so with the trailing CRLF the
	// line is exactly 76. A fold after that CRLF would add a blank line, which
	// ends the header block and hides every header that follows.
	input := "Subject:_" + strings.Repeat("a", 65) + "\r\n"
	b := stringutil.Wrap(76, input)
	got := string(b)

	if got != input {
		t.Errorf("got: %q, want: %q", got, input)
	}
}

func TestWrapKeepsEncodedWordWhole(t *testing.T) {
	subject := strings.Repeat("é", 20)
	encv := mime.BEncoding.Encode("utf-8", subject)
	b := stringutil.Wrap(76, "Subject:_", encv, "\r\n")
	got := string(b)

	if !strings.Contains(got, encv) {
		t.Errorf("encoded word was split: got: %q, want it to contain %q", got, encv)
	}

	// Unfold the way a parser does, then decode. A split word does not decode.
	value := strings.TrimSuffix(strings.TrimPrefix(got, "Subject:_"), "\r\n")
	value = strings.ReplaceAll(value, "\r\n ", " ")
	decoded, err := new(mime.WordDecoder).DecodeHeader(value)
	if err != nil {
		t.Fatalf("DecodeHeader: %v", err)
	}
	if decoded != subject {
		t.Errorf("got: %q, want: %q", decoded, subject)
	}
}

func TestWrap(t *testing.T) {
	testCases := []struct {
		input, want string
	}{
		{
			"one two three",
			"one\r\n two\r\n three",
		},
		{
			"a bb ccc dddd eeeee ffffff",
			"a bb\r\n ccc\r\n dddd\r\n eeeee\r\n ffffff",
		},
		{
			"aaaaaa bbbbb cccc ddd ee f",
			"aaaaaa\r\n bbbbb\r\n cccc\r\n ddd\r\n ee f",
		},
		{
			"1 3 5 1 3 5 1 3 5",
			"1 3 5\r\n 1 3 5\r\n 1 3 5",
		},
		{
			"55555 55555 55555",
			"55555\r\n 55555\r\n 55555",
		},
		{
			"666666 666666 666666",
			"666666\r\n 666666\r\n 666666",
		},
		{
			"7777777 7777777 7777777",
			"7777777\r\n 7777777\r\n 7777777",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			b := stringutil.Wrap(6, tc.input)
			got := string(b)
			if got != tc.want {
				t.Errorf("got: %q, want: %q", got, tc.want)
			}
		})
	}
}
