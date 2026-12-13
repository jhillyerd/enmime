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

	ls := -1 // Last seen space index
	lw := -1 // Last written byte index
	ll := 0  // Length of current line
	for i := 0; i < len(input); i++ {
		ll++
		switch input[i] {
		case ' ', '\t':
			ls = i
		}
		if ll >= maxLen {
			if ls >= 0 {
				output = append(output, input[lw+1:ls]...)
				output = append(output, '\r', '\n', ' ')
				lw = ls // Jump over the space we broke on
				ll = 1  // Count leading space above
				// Rewind
				i = lw + 1
				ls = -1
			} else if !breakable {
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
