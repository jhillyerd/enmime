package stringutil

import "bytes"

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
		if ll >= maxLen && !blocked {
			switch {
			case ls >= 0:
				output = append(output, input[lw+1:ls]...)
				output = append(output, '\r', '\n', ' ')
				lw = ls // Jump over the space we broke on
				ll = 1  // Count leading space above
				// Rewind
				i = lw + 1
				ls = -1
			case !breakable && insideEncodedWord(input, i):
				// An RFC 2047 encoded word decodes only as a whole, so it is
				// never split. Wait for the next space instead.
				blocked = true
			case !breakable:
				// RFC 5322 allows a fold inside a word, so a line with no word
				// boundary at all still respects maxLen.
				output = append(output, input[lw+1:i+1]...)
				output = append(output, '\r', '\n', ' ')
				lw = i
				ll = 1 // Count leading space above
			}
		}
	}

	return append(output, input[lw+1:]...)
}

// insideEncodedWord reports whether i sits between the "=?" and "?=" of an
// RFC 2047 encoded word that has no space in it. Such a word decodes only as a
// whole, so a fold inside it makes the header unreadable.
func insideEncodedWord(input []byte, i int) bool {
	start := bytes.LastIndex(input[:i+1], []byte("=?"))
	if start < 0 {
		return false
	}
	end := bytes.Index(input[i:], []byte("?="))
	if end < 0 {
		return false
	}
	return !bytes.ContainsAny(input[start:i+end+2], " \t\r\n")
}
