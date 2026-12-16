package stringutil_test

import (
	"mime"
	"strings"
	"testing"
	"unicode/utf8"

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

func TestWrapFoldsPastAnUnclosedOpener(t *testing.T) {
	// "=?" with no "?=" is plain text, so it may be folded like any word.
	input := "=?" + strings.Repeat("a", 20)
	want := "=?" + strings.Repeat("a", 8) + "\r\n " + strings.Repeat("a", 9) + "\r\n aaa"
	b := stringutil.Wrap(10, input)
	got := string(b)

	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}
}

func TestWrapFoldsALongValue(t *testing.T) {
	// A megabyte with no space and an unclosed opener used to rescan the whole
	// prefix at every fold. The fold still has to land and keep every byte.
	input := "=?" + strings.Repeat("a", 1<<20)
	b := stringutil.Wrap(76, input)
	got := string(b)

	if strings.Count(got, "\r\n ") < 10 {
		t.Errorf("a long value was not folded: %d folds", strings.Count(got, "\r\n "))
	}
	if strings.ReplaceAll(got, "\r\n ", "") != input {
		t.Error("folding changed the value")
	}
}

func TestWrapResumesFoldingAfterAnEncodedWord(t *testing.T) {
	// The word is protected, but nothing after it is: the plain suffix has no
	// space, so it used to stay on one line once the fold was blocked.
	encv := mime.BEncoding.Encode("utf-8", strings.Repeat("é", 20))
	input := encv + strings.Repeat("a", 2000)
	got := string(stringutil.Wrap(76, "Subject:_", input, "\r\n"))

	if !strings.Contains(got, encv) {
		t.Errorf("encoded word was split: got: %q", got)
	}
	if n := strings.Count(got, "\r\n "); n < 20 {
		t.Errorf("the suffix was not folded: %d folds", n)
	}
	// The line that holds the word is allowed to overflow: the word is kept
	// whole, so nothing can be folded inside it.
	for i, line := range strings.Split(got, "\r\n") {
		if strings.Contains(line, encv) {
			continue
		}
		if len(line) > 76 {
			t.Errorf("line %d is %d bytes, want at most 76: got: %q", i, len(line), line)
		}
	}
}

func TestWrapFoldsOnRuneBoundaries(t *testing.T) {
	// RawContent leaves a value unencoded, so a hard fold meets multi-byte
	// runes. Unfolding keeps the folded whitespace, so a split rune shows up as
	// invalid UTF-8.
	input := "Subject:_" + strings.Repeat("é", 40)
	got := string(stringutil.Wrap(76, input))
	unfolded := strings.ReplaceAll(got, "\r\n", "")

	if !utf8.ValidString(unfolded) {
		t.Errorf("a fold split a rune: got: %q", got)
	}
	if !strings.Contains(got, "\r\n ") {
		t.Errorf("a long value was not folded: got: %q", got)
	}
}

func TestWrapFoldsRepeatedOpeners(t *testing.T) {
	// Each opener is rejected on the same closer. The scan used to advance one
	// byte per opener, which is quadratic on this value.
	input := strings.Repeat("=?a", 50_000) + "\n?="
	got := string(stringutil.Wrap(76, input))

	if strings.ReplaceAll(got, "\r\n ", "") != input {
		t.Error("folding changed the value")
	}
	// A line that already carries the raw LF is not a folded line.
	for i, line := range strings.Split(got, "\r\n") {
		if strings.Contains(line, "\n") {
			continue
		}
		if len(line) > 76 {
			t.Errorf("line %d is %d bytes, want at most 76", i, len(line))
		}
	}
}

func TestWrapKeepsAFoldAtTheFinalWord(t *testing.T) {
	// A value that fits exactly still folds at its last space; the end-of-input
	// guard is for hard folds, which would add nothing there.
	got := string(stringutil.Wrap(6, "aa bbb"))

	if got != "aa\r\n bbb" {
		t.Errorf(`got: %q, want: "aa\r\n bbb"`, got)
	}
}

func TestWrapKeepsTheOpeningEqualOfAnEncodedWord(t *testing.T) {
	// The mask used to start after the opening `=`, so a fold could land
	// between it and the `?` and leave `=\r\n ?...`, which cannot decode.
	// No space in the value, so the line is folded inside the word and the
	// opening `=` of the encoded word lands on the fold point.
	field := strings.Repeat("a", 75)
	value := "=?utf-8?q?" + strings.Repeat("x", 12) + "?="

	got := string(stringutil.Wrap(76, field+value))

	if strings.Contains(got, "=\r\n ?") {
		t.Errorf("fold split the encoded word opening: %q", got)
	}
}

func TestWrapFoldsRepeatedOpenersOnSeparateLines(t *testing.T) {
	// Openers separated by a line feed share one closer across the newlines, so
	// the scan must not search for that closer again at every opener. Without
	// the cache each opener rescans the rest of the value, which is quadratic:
	// this many openers does not finish in a test run's patience.
	input := strings.Repeat("=?a\n", 2_000_000) + "?="
	got := string(stringutil.Wrap(76, input))

	if strings.ReplaceAll(got, "\r\n ", "") != input {
		t.Error("folding changed the value")
	}
}

func TestWrapWidensALineForARuneThatCannotFit(t *testing.T) {
	// A rune wider than maxLen cannot fit any line whole, so the line runs over
	// its limit by that rune instead of splitting it.
	input := "ééé"
	got := string(stringutil.Wrap(2, input))

	if strings.ReplaceAll(got, "\r\n ", "") != input {
		t.Errorf("folding changed the value: %q", got)
	}
	for _, line := range strings.Split(got, "\r\n ") {
		if !utf8.ValidString(line) {
			t.Errorf("line is not valid UTF-8: %q", line)
		}
	}
}

func BenchmarkWrapLongValue(b *testing.B) {
	input := "=?" + strings.Repeat("a", 1<<20)
	b.SetBytes(int64(len(input)))
	for range b.N {
		stringutil.Wrap(76, input)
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
