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
			case !breakable && wordMask[i]:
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
		if bytes.ContainsAny(input[open:end+2], " \t\r\n") {
			// A space ends the word, so this opener is plain text; look for
			// another opener after it.
			from = open + 1
			continue
		}
		for i := open + 1; i <= end; i++ {
			mask[i] = true
		}
		from = end + 2
	}
	return mask
}
