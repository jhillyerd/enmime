package stringutil

import (
	"bytes"
	"unicode/utf8"
)

// Wrap builds a byte slice from strs, wrapping on word boundaries before maxLen chars
func Wrap(maxLen int, strs ...string) []byte {
	total := 0
	for _, s := range strs {
		total += len(s)
	}
	input := make([]byte, 0, total)
	for _, s := range strs {
		input = append(input, []byte(s)...)
	}

	if total < maxLen {
		// Doesn't need to be wrapped
		return input
	}

	margin := (total / maxLen) * 6
	output := make([]byte, 0, total+margin)

	// Without a space or tab there is no word boundary to break on, so a long
	// unbroken line is folded at the limit instead of overflowing.
	breakable := bytes.ContainsAny(input, " \t")

	// An encoded word is found once, in a forward pass, instead of searching
	// the whole prefix at every fold. The mask is only needed when the input
	// has no word boundary to break on.
	var wordMask []bool
	if !breakable {
		wordMask = encodedWordMask(input)
	}

	ls := -1         // Last seen space index
	lw := -1         // Last written byte index
	ll := 0          // Length of current line
	blocked := false // An encoded word overflows this line: wait for a space
	for i := 0; i < len(input); i++ {
		ll++
		switch input[i] {
		case ' ', '\t':
			ls = i
			blocked = false
		case '\n':
			// A CRLF already in the input ends its line. It is not part of the
			// next line's budget, and nothing may be folded after it: a fold
			// there adds a blank line, which ends the header block.
			output = append(output, input[lw+1:i+1]...)
			ls = -1
			lw = i
			ll = 0
			blocked = false
			continue
		}
		if blocked && !wordMask[i] {
			// The encoded word ended, so folding may resume. A plain suffix
			// after it used to stay on one line.
			blocked = false
		}
		if ll >= maxLen && !blocked && canFoldAt(input, i) {
			switch {
			case ls >= 0:
				output = append(output, input[lw+1:ls]...)
				output = append(output, '\r', '\n', ' ')
				lw = ls // Jump over the space we broke on
				ll = 1  // Count leading space above
				// Rewind
				i = lw + 1
				ls = -1
			case !breakable && wordMask[i]:
				// An RFC 2047 encoded word decodes only as a whole, so it is
				// never split. Wait for the next space instead.
				blocked = true
			case !breakable:
				// RFC 5322 allows a fold inside a word, so a line with no word
				// boundary at all still respects maxLen. The cut never splits a
				// UTF-8 rune, which would leave the value undecodable.
				cut := foldCut(input, i, lw+1)
				output = append(output, input[lw+1:cut+1]...)
				output = append(output, '\r', '\n', ' ')
				lw = cut
				ll = 1 + i - cut // Count leading space above and bytes past the cut
			}
		}
	}

	return append(output, input[lw+1:]...)
}

// canFoldAt reports whether a fold may go after input[i]. A fold before the end
// of a line that already ends in CRLF would add an empty line, which ends the
// header block, and a fold at the very end adds nothing.
func canFoldAt(input []byte, i int) bool {
	if input[i] == '\r' || input[i] == '\n' || i+1 >= len(input) {
		return false
	}
	return input[i+1] != '\r' && input[i+1] != '\n'
}

// foldCut returns the last byte index, at or before i and not before floor,
// where a fold keeps every UTF-8 rune whole: the byte after the cut must start
// a rune.
func foldCut(input []byte, i, floor int) int {
	for i > floor && i+1 < len(input) && !utf8.RuneStart(input[i+1]) {
		i--
	}
	return i
}

// encodedWordMask marks the bytes that end a line which may not be folded
// because an RFC 2047 encoded word with no space in it continues past them.
// Such a word decodes only as a whole, so a fold inside it makes the header
// unreadable. One forward pass keeps the fold scan linear; the check used to
// search the whole prefix at every fold, which is quadratic on a long value.
func encodedWordMask(input []byte) []bool {
	mask := make([]bool, len(input))
	for from := 0; from < len(input); {
		open := bytes.Index(input[from:], []byte("=?"))
		if open < 0 {
			break
		}
		open += from
		end := bytes.Index(input[open:], []byte("?="))
		if end < 0 {
			// An opener with no close is not a word, so nothing after it is
			// protected and the scan is done.
			break
		}
		end += open
		if w := bytes.IndexAny(input[open:end+2], " \t\r\n"); w >= 0 {
			// A space ends the word, so this opener is plain text. Every
			// opener before that space has the same rejected closer, so the
			// scan resumes after it instead of one byte on, which made a
			// value of repeated openers quadratic.
			from = open + w + 1
			continue
		}
		for i := open + 1; i <= end; i++ {
			mask[i] = true
		}
		from = end + 2
	}
	return mask
}
