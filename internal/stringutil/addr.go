package stringutil

import (
	"bytes"
	"net/mail"
	"strings"
)

// JoinAddress formats a slice of Address structs such that they can be used in a To or Cc header.
func JoinAddress(addrs []mail.Address) string {
	if len(addrs) == 0 {
		return ""
	}
	buf := &bytes.Buffer{}
	for i, a := range addrs {
		if i > 0 {
			_, _ = buf.WriteString(", ")
		}
		_, _ = buf.WriteString(a.String())
	}
	return buf.String()
}

// EnsureCommaDelimitedAddresses is used by AddressList to ensure that address lists are properly
// delimited.
func EnsureCommaDelimitedAddresses(s string) string {
	// This normalizes the whitespace, but may interfere with CFWS (comments with folding whitespace)
	// RFC-5322 3.4.0:
	//      because some legacy implementations interpret the comment,
	//      comments generally SHOULD NOT be used in address fields
	//      to avoid confusing such implementations.
	s = strings.Join(strings.Fields(s), " ")

	inQuotes := false
	inDomain := false
	escapeSequence := false
	inAngles := false
	inGroup := false
	commentDepth := 0
	sb := strings.Builder{}
	skipTo := 0
	for i, r := range s {
		if i < skipTo {
			continue
		}
		if escapeSequence {
			escapeSequence = false
			sb.WriteRune(r)
			continue
		}
		if commentDepth > 0 {
			// Keep comments as they are, so a colon in "(role:admin)" doesn't open a group.
			switch r {
			case '\\':
				escapeSequence = true
			case '(':
				commentDepth++
			case ')':
				commentDepth--
			}
			sb.WriteRune(r)
			continue
		}
		if r == '(' && !inQuotes && !inAngles {
			commentDepth++
			sb.WriteRune(r)
			continue
		}
		if r == '"' {
			inQuotes = !inQuotes
			sb.WriteRune(r)
			continue
		}

		if r == '<' {
			if inDomain && !inQuotes && !inAngles {
				// An unquoted address is the display name, as in
				// "joe@example.com <joe@example.com>". Quote it.
				if before, name, ok := splitBareName(sb.String()); ok {
					sb.Reset()
					sb.WriteString(before + `"` + strings.ReplaceAll(name, `\`, `\\`) + `" `)
					inDomain = false
				}
			}
			inAngles = true
			sb.WriteRune(r)
			continue
		}

		if r == '>' {
			inAngles = false
			sb.WriteRune(r)
			continue
		}

		if inQuotes {
			if r == '\\' {
				escapeSequence = true
				sb.WriteRune(r)
				continue
			}
		} else {
			if r == ':' && !inAngles && !inDomain {
				// Start of a group, as in "Team: a@example.com, b@example.com;".
				inGroup = true
				sb.WriteRune(r)
				continue
			}
			if r == ';' && inGroup && !inAngles {
				// Keep the semicolon that ends the group along with any comment after it,
				// and separate the group from an address that follows.
				inGroup = false
				inDomain = false
				sb.WriteRune(r)
				rest := skipCFWS(s[i+1:])
				comment := strings.TrimRight(s[i+1:len(s)-len(rest)], " ")
				sb.WriteString(comment)
				skipTo = i + 1 + len(comment)
				if rest != "" && rest[0] != ',' {
					sb.WriteRune(',')
				}
				continue
			}
			if r == '@' {
				inDomain = true
				sb.WriteRune(r)
				continue
			}
			if inDomain {
				if r == ';' {
					inDomain = false
					// Treat repeated separators, as in "a@example.com;; b@example.com",
					// as a single one.
					sep := s[i : len(s)-len(strings.TrimLeft(s[i:], "; "))]
					skipTo = i + strings.LastIndexByte(sep, ';') + 1
					if skipTo == len(s) {
						// omit trailing semicolon
						continue
					}

					sb.WriteRune(',')
					continue
				}
				if r == ',' {
					inDomain = false
					sb.WriteRune(r)
					continue
				}
				if r == ' ' && !inAngles {
					if strings.HasPrefix(s[i:], " <") {
						if _, _, ok := splitBareName(sb.String()); ok {
							// Leave the display name to be quoted at the angle bracket.
							continue
						}
					}
					// The address ends here. Keep a comment that follows it, as in
					// "joe@example.com (Joe)", and only add a comma if another address
					// follows, after the comment.
					rest := skipCFWS(s[i:])
					cfws := s[i : len(s)-len(rest)]
					skipTo = i + len(cfws)
					if rest == "" || rest[0] == ',' || rest[0] == ';' {
						// Leave a semicolon to be handled as a separator.
						inDomain = rest != "" && rest[0] == ';'
						sb.WriteString(cfws)
						continue
					}
					inDomain = false
					sb.WriteString(strings.TrimRight(cfws, " "))
					sb.WriteString(", ")
					continue
				}
			}

			if inAngles && r == ' ' {
				continue
			}
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// splitBareName splits s before its last address, if that one has no quotes, comments or
// angle brackets, and so may be the display name of the angle-addr that follows s.
func splitBareName(s string) (before, name string, ok bool) {
	start := strings.LastIndexAny(s, ",;:\"()<>") + 1
	if start > 0 && !strings.ContainsRune(",;:", rune(s[start-1])) {
		return "", "", false
	}
	name = strings.TrimLeft(s[start:], " ")
	return s[:len(s)-len(name)], name, true
}

// skipCFWS returns s without its leading spaces and comments.
func skipCFWS(s string) string {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && depth > 0:
			i++
		case c == '(':
			depth++
		case c == ')' && depth > 0:
			depth--
		case c != ' ' && depth == 0:
			return s[i:]
		}
	}
	return ""
}
