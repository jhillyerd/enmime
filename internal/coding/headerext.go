package coding

import (
	"fmt"
	"io"
	"mime"
	"regexp"
	"strings"
)

// rfc2231Language matches a language tag as defined by RFC 2231 section 7, which uses the
// RFC 1766 grammar: one or more one to eight letter segments separated by "-", as in "en-US".
var rfc2231Language = regexp.MustCompile(`^[a-zA-Z]{1,8}(-[a-zA-Z]{1,8})*$`)

// NewExtMimeDecoder creates new MIME word decoder which allows decoding of additional charsets.
func NewExtMimeDecoder() *mime.WordDecoder {
	return &mime.WordDecoder{
		CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
			// RFC 2231 section 5 allows a language after the charset, as in =?UTF-8*en?Q?...?=
			charset, err := stripRFC2231Language(charset)
			if err != nil {
				return nil, err
			}
			return NewCharsetReader(charset, input)
		},
	}
}

// stripRFC2231Language removes the RFC 2231 section 5 language that may follow the charset of
// an encoded word, as in "UTF-8*en".  A malformed language, such as the empty tag in
// "UTF-8*" or "UTF-8*bad*extra", is rejected so the encoded word is left undecoded instead of
// being read with a charset its author never specified.
func stripRFC2231Language(charset string) (string, error) {
	base, language, found := strings.Cut(charset, "*")
	if !found {
		return charset, nil
	}
	if !rfc2231Language.MatchString(language) {
		return "", fmt.Errorf("invalid RFC 2231 language %q in charset %q", language, charset)
	}
	return base, nil
}

// DecodeExtHeader decodes a single line (per RFC 2047, aka Message Header Extensions) using Golang's
// mime.WordDecoder.
func DecodeExtHeader(input string) string {
	if !strings.Contains(input, "=?") {
		// Don't scan if there is nothing to do here
		return input
	}

	header, err := NewExtMimeDecoder().DecodeHeader(input)
	if err != nil {
		return input
	}

	return header
}

// RFC2047Decode returns a decoded string if the input uses RFC2047 encoding, otherwise it will
// return the input.
//
// RFC2047 Example: `=?UTF-8?B?bmFtZT0iw7DCn8KUwoo=?=`
func RFC2047Decode(s string) string {
	s, _ = rfc2047DecodeAll(s)
	return s
}

// RFC2047DecodePair is like RFC2047Decode, but for a single `key=value` parameter. If decoding
// changed the input, the value after the first `=` is wrapped in double quotes as needed.
func RFC2047DecodePair(s string) string {
	s, decoded := rfc2047DecodeAll(s)
	if !decoded {
		return s
	}

	return QuotePairValue(s)
}

// QuotePairValue wraps the value after the first `=` of a key=value parameter in double quotes,
// unless it is already quoted.
func QuotePairValue(s string) string {
	key, value, found := strings.Cut(s, "=")
	if !found {
		return s
	}

	// Add quotes as needed.
	if !strings.HasPrefix(value, "\"") {
		value = `"` + value
	}
	if !strings.HasSuffix(value, "\"") {
		value += `"`
	}

	return fmt.Sprintf("%s=%s", key, value)
}

// rfc2047DecodeAll repeatedly decodes s, reporting whether any decoding took place.
func rfc2047DecodeAll(s string) (string, bool) {
	// Convert CR/LF to spaces.
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)

	decoded := false
	for {
		next, err := rfc2047Recurse(s)
		if err != nil {
			return s, decoded
		}
		s, decoded = next, true
	}
}

// rfc2047Recurse is called for if the value contains content encoded in RFC2047 format and decodes
// it.
func rfc2047Recurse(s string) (string, error) {
	us := strings.ToUpper(s)
	if !strings.Contains(us, "?Q?") && !strings.Contains(us, "?B?") {
		return s, io.EOF
	}

	var val string
	if val = DecodeExtHeader(s); val == s {
		if val = DecodeExtHeader(fixRFC2047String(val)); val == s {
			return val, io.EOF
		}
	}

	return val, nil
}

// rfc2047Word matches an encoded word that may have whitespace inside it.  A word that is never
// terminated runs to the end of the string.
var rfc2047Word = regexp.MustCompile(
	`(?s)=\?[^?=]*\?[\r\n ]*[bBqQ][\r\n ]*\?.*?(\?[\r\n ]*=|$)`)

// rfc2047Whitespace removes the characters that must not appear inside an encoded word.
var rfc2047Whitespace = strings.NewReplacer("\n", "", "\r", "", " ", "")

// fixRFC2047String removes the following characters from the encoded words of an RFC2047
// string: '\n', '\r' and ' '.  The text around the encoded words is left alone, and so are encoded
// words that can already be decoded.
func fixRFC2047String(s string) string {
	return rfc2047Word.ReplaceAllStringFunc(s, func(word string) string {
		if DecodeExtHeader(word) != word {
			return word
		}
		return rfc2047Whitespace.Replace(word)
	})
}
