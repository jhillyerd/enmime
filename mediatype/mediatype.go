package mediatype

import (
	"encoding/base64"
	"fmt"
	"mime"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	_utf8 "unicode/utf8"

	"github.com/jhillyerd/enmime/v2/internal/coding"
	"github.com/jhillyerd/enmime/v2/internal/stringutil"
	"github.com/pkg/errors"
)

const (
	// Standard MIME content types
	ctAppPrefix       = "application/"
	ctAppOctetStream  = "application/octet-stream"
	ctMultipartMixed  = "multipart/mixed"
	ctMultipartPrefix = "multipart/"
	ctTextPrefix      = "text/"
	ctTextPlain       = "text/plain"

	// Used as a placeholder in case of malformed Content-Type headers
	ctPlaceholder = "x-not-a-mime-type/x-not-a-mime-type"
	// Used as a placeholder param value in case of malformed
	// Content-Type/Content-Disposition parameters that lack values.
	// E.g.: Content-Type: text/html;iso-8859-1
	pvPlaceholder = "not-a-param-value"

	utf8 = "utf-8"
)

// ParseOptions controls the parsing of content-type and media-type strings.
type ParseOptions struct {
	StripMediaTypeInvalidCharacters bool
}

// Parse is a more tolerant implementation of Go's mime.ParseMediaType function.
//
// Tolerances accounted for:
//   - Missing ';' between content-type and media parameters
//   - Repeating media parameters
//   - Unquoted values in media parameters containing 'tspecials' characters
//   - Newline characters
func Parse(ctype string) (mtype string, params map[string]string, invalidParams []string, err error) {
	return ParseWithOptions(ctype, ParseOptions{})
}

// rfc2231SegmentRe matches RFC 2231 continuation parameter names such as "filename*0*" or
// "filename*1", and extended single-value parameter names such as "filename*".
var rfc2231SegmentRe = regexp.MustCompile(`(?i)^([a-z0-9!#$&\-^_.+]+)\*(\d*)(\*?)$`)

// assembleRFC2231Params detects RFC 2231 extended or multi-segment continuation parameters
// (paramname*, paramname*N=, or paramname*N*=) in a media type or content-disposition string,
// assembles their values in segment order, applies charset conversion, and returns a new string
// where the continuation parameters are replaced by a single decoded parameter. This is needed
// because Go's standard mime.ParseMediaType only supports UTF-8 and US-ASCII in RFC 2231
// charset-encoded parameters.
func assembleRFC2231Params(ctype string) string {
	parts := stringutil.SplitUnquoted(ctype, ';', '"')
	if len(parts) < 2 {
		return ctype
	}

	type segment struct {
		partIdx int
		segNum  int
		encoded bool   // trailing * means percent-encoded value
		value   string // raw value (may include charset'' prefix)
	}

	byBase := map[string][]segment{}
	for i := 1; i < len(parts); i++ {
		trimmed := strings.TrimSpace(parts[i])
		before, after, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}
		paramName := strings.TrimSpace(before)
		value := after

		m := rfc2231SegmentRe.FindStringSubmatch(paramName)
		if m == nil {
			continue
		}
		baseName := strings.ToLower(m[1])
		var segNum int
		if m[2] != "" {
			segNum, _ = strconv.Atoi(m[2])
		}
		// A trailing * on the parameter name (filename*2* or the extended single-value form
		// filename*) marks the value as percent-encoded.
		encoded := m[3] == "*" || m[2] == ""

		byBase[baseName] = append(byBase[baseName], segment{
			partIdx: i,
			segNum:  segNum,
			encoded: encoded,
			value:   value,
		})
	}

	if len(byBase) == 0 {
		return ctype
	}

	removals := map[int]bool{}
	var additions []string

	for baseName, segs := range byBase {
		slices.SortFunc(segs, func(a, b segment) int {
			return a.segNum - b.segNum
		})

		charset := "us-ascii"
		charsetFound := false

		// RFC 2231 only permits a charset'language' prefix in extended (asterisk) segments;
		// plain name*N= values are taken literally. Some MUAs (Outlook) repeat the
		// prefix on every extended segment; strip it from each and remember the first.
		// Trim surrounding whitespace (e.g. from folded headers) and unwrap quotes on
		// both plain (RFC 2231 §4.1) and extended segments before decoding.
		stripped := make([]string, len(segs))
		for i, seg := range segs {
			val := strings.TrimSpace(seg.value)
			if len(val) >= 2 && strings.HasPrefix(val, `"`) && strings.HasSuffix(val, `"`) {
				val = dropBackslashEscapes(val[1:len(val)-1], func(c byte) bool {
					return c == '\\' || c == '"'
				})
			}
			if seg.encoded {
				if cs, afterCS, found := strings.Cut(val, "'"); found {
					if _, rest, found := strings.Cut(afterCS, "'"); found {
						if !charsetFound {
							charset = cs
							charsetFound = true
						}
						val = rest
					}
				}
			}
			stripped[i] = val
		}

		// Gaps in the segment numbering (e.g. 0, 2) are treated as empty: the present
		// segments are assembled in order, which avoids the garbage an index-based
		// concatenation would produce.
		//
		// Adjacent encoded segments are accumulated as raw percent-encoded text and
		// decoded only when flushed — before a plain segment interrupts the run and
		// once after the loop — so escape triplets split across segment boundaries
		// (e.g. "...%2" + "4b...") decode correctly instead of failing per segment.
		rawBytes := make([]byte, 0)
		failed := false
		var pending strings.Builder // encoded text not yet percent-decoded
		flushPending := func() {
			if failed || pending.Len() == 0 {
				return
			}
			decoded, err := url.PathUnescape(pending.String())
			if err != nil {
				failed = true
				return
			}
			rawBytes = append(rawBytes, decoded...)
			pending.Reset()
		}
		for i := range segs {
			val := stripped[i]
			if segs[i].encoded {
				pending.WriteString(val)
				continue
			}
			flushPending()
			if failed {
				break
			}
			rawBytes = append(rawBytes, val...)
		}
		flushPending()
		if failed {
			// Malformed percent-encoding: preserve the raw segment values as a plain quoted
			// parameter rather than silently dropping or partially decoding the filename.
			for _, seg := range segs {
				removals[seg.partIdx] = true
			}
			additions = append(additions, " "+baseName+`="`+rfc2231EscapeQuoted(strings.Join(stripped, ""))+"\"")
			continue
		}

		// Single-segment us-ascii/utf-8 params without whitespace around the value are
		// handled directly by Go's mime.ParseMediaType; leave them untouched. Aliases like
		// "utf8" and "ascii" are rejected by mime.decode2231Enc and must be rewritten as
		// canonical utf-8, and trailing whitespace would otherwise be quoted into the value
		// by consumeParam.
		charsetLower := strings.ToLower(charset)
		isStdlibCharset := charsetLower == "us-ascii" || charsetLower == "utf-8"
		if len(segs) == 1 && segs[0].segNum == 0 {
			if segs[0].encoded && !charsetFound {
				continue
			}
			rawPart := parts[segs[0].partIdx]
			hasOuterSpace := segs[0].value != strings.TrimSpace(segs[0].value) ||
				rawPart != strings.TrimRightFunc(rawPart, unicode.IsSpace)
			if isStdlibCharset && !hasOuterSpace {
				continue
			}
		}

		for _, seg := range segs {
			removals[seg.partIdx] = true
		}

		var utf8Val string
		var err error
		if !charsetFound && !slices.ContainsFunc(segs, func(s segment) bool { return s.encoded }) &&
			_utf8.Valid(rawBytes) {
			// Plain segments carry no charset: keep raw UTF-8 instead of decoding it as the
			// default us-ascii, which maps to Windows-1252.
			utf8Val = string(rawBytes)
		} else {
			utf8Val, err = coding.ConvertToUTF8String(charset, rawBytes)
		}
		if err != nil {
			// Unknown or bogus charset: preserve the percent-encoded value as a plain quoted
			// parameter rather than silently dropping it.
			for _, seg := range segs {
				removals[seg.partIdx] = true
			}
			additions = append(additions, " "+baseName+`="`+rfc2231EscapeQuoted(strings.Join(stripped, ""))+"\"")
			continue
		}

		// Produce a single-segment RFC 2231 parameter so that Go's mime.ParseMediaType can
		// decode it without further transformation. Using the charset-encoded form avoids
		// non-ASCII bytes in the raw string, which would otherwise be re-encoded to RFC 2047
		// by fixUnquotedSpecials.
		additions = append(additions, " "+baseName+"*=utf-8''"+rfc2231PercentEncode(utf8Val))
	}

	if len(removals) == 0 {
		return ctype
	}

	var result strings.Builder
	result.WriteString(parts[0])
	for i := 1; i < len(parts); i++ {
		if removals[i] {
			continue
		}
		result.WriteByte(';')
		result.WriteString(parts[i])
	}
	for _, add := range additions {
		result.WriteByte(';')
		result.WriteString(add)
	}
	return result.String()
}

// rfc2231EscapeQuoted escapes backslashes and double quotes in s so it can be embedded in a
// quoted-string parameter value.
func rfc2231EscapeQuoted(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '"':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// rfc2231PercentEncode percent-encodes a UTF-8 string for use in an RFC 2231 parameter value.
// Only unreserved token characters (alphanumeric and !#$&-^_.+~) are left unencoded.
func rfc2231PercentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '!' || c == '#' || c == '$' || c == '&' || c == '+' ||
			c == '-' || c == '.' || c == '^' || c == '_' || c == '`' || c == '|' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// ParseWithOptions parses media-type with additional options controlling the parsing behavior.
func ParseWithOptions(ctype string, options ParseOptions) (mtype string, params map[string]string, invalidParams []string, err error) {
	mtype, params, err = mime.ParseMediaType(
		fixNewlines(fixUnescapedQuotes(fixUnquotedSpecials(fixMangledMediaType(assembleRFC2231Params(removeTrailingHTMLTags(ctype)), ';', options)))))
	if err != nil {
		if err.Error() == "mime: no media type" {
			return "", nil, nil, nil
		}
		return "", nil, nil, errors.WithStack(err)
	}

	if mtype == ctPlaceholder {
		mtype = ""
	}
	for name, value := range params {
		if value != pvPlaceholder {
			continue
		}
		invalidParams = append(invalidParams, name)
		delete(params, name)
	}

	return mtype, params, invalidParams, nil
}

// fixMangledMediaType is used to insert ; separators into media type strings that lack them, and
// remove repeated parameters.
func fixMangledMediaType(mtype string, sep rune, options ParseOptions) string {
	strsep := string([]rune{sep})
	if mtype == "" {
		return ""
	}

	parts := stringutil.SplitUnquoted(mtype, sep, '"')
	// Appending to a string copies all of it, which is quadratic in the number of parameters.
	var b strings.Builder
	b.Grow(len(mtype) + len(parts))
	seen := map[string]bool{}
	if strings.Contains(parts[0], "=") {
		// A parameter pair at this position indicates we are missing a content-type.
		parts[0] = fmt.Sprintf("%s%s %s", ctAppOctetStream, strsep, parts[0])
		parts = strings.Split(strings.Join(parts, strsep), strsep)
	}

	for i, p := range parts {
		switch i {
		case 0:
			if p == "" {
				// The content type is completely missing. Put in a placeholder.
				p = ctPlaceholder
			}
			// Remove invalid characters (specials)
			if options.StripMediaTypeInvalidCharacters {
				p = removeTypeSpecials(p)
			}
			// Check for missing token after slash.
			if strings.HasSuffix(p, "/") {
				switch p {
				case ctTextPrefix:
					p = ctTextPlain
				case ctAppPrefix:
					p = ctAppOctetStream
				case ctMultipartPrefix:
					p = ctMultipartMixed
				default:
					// Safe default
					p = ctAppOctetStream
				}
			}
			// Remove extra ctype parts
			if strings.Count(p, "/") > 1 {
				ps := strings.SplitN(p, "/", 3)
				p = strings.Join(ps[0:2], "/")
			}
		default:
			if len(p) == 0 {
				// Ignore trailing separators.
				continue
			}

			if len(strings.TrimSpace(p)) == 0 {
				// Ignore empty parameters.
				continue
			}

			if !strings.Contains(p, "=") {
				p = p + "=" + pvPlaceholder
			}

			// RFC-2047 encoded attribute name.
			p = decodeRFC2047Param(p)

			pair := strings.SplitAfter(p, "=")

			if strings.TrimSpace(pair[0]) == "=" {
				// Ignore unnamed parameters.
				continue
			}

			// Ignore repeated parameters. Compare exact param names
			// case-insensitively (RFC 2045 §5.1), not by substring (#162).
			key := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(pair[0], "=")))
			if seen[key] {
				continue
			}

			if strings.ContainsAny(pair[0], "()<>@,;:\"\\/[]?") {
				// Attribute is a strict token and cannot be a quoted-string.  If any of the above
				// characters are present in a token it must be quoted and is therefor an invalid
				// attribute.  Discard the pair.
				continue
			}

			seen[key] = true
		}

		// Only terminate with semicolon if not the last parameter and if it doesn't already have a
		// semicolon. What was written so far is empty or ends with one, so p alone decides.
		if i != len(parts)-1 && !strings.HasSuffix(p, ";") {
			// Remove whitespace between parameter=value and ;
			p = strings.TrimRight(p, " \t") + ";"
		}
		b.WriteString(p)
	}

	return strings.TrimSuffix(b.String(), ";")
}

// decodeRFC2047Param decodes RFC 2047 encoded words within a single key=value parameter chunk.
//
// The text of an encoded word is literal, but once it is in the quoted-string, the passes that
// follow read it as header syntax: a double quote would end the quoted-string it sits in (and
// confuse fixUnescapedQuotes into extending the value across unrelated parameters), and
// consumeParam would take a backslash for a quoted-pair escape and drop it when it RFC
// 2047-encodes the value. So a word inside the value is left in place when its text contains
// either. A word left in place keeps the header syntax well-formed; it is decoded later, after
// the header has been split into parameters, by coding.DecodeExtHeader in setupContentHeaders.
// Its surface is still quoted-string content, though, so when that holds a backslash or a double
// quote itself, as Go's Q encoder leaves them, the text is carried in a B-encoded word the
// parser cannot alter. An encoded word standing for the parameter name or for a whole name=value
// pair is always decoded, as the chunk could not be split into name and value otherwise.
//
// https://github.com/jhillyerd/enmime/issues/384
func decodeRFC2047Param(p string) string {
	decoded := coding.RFC2047DecodePair(p)
	// A word can only need keeping if decoding brought a backslash or a double quote into the
	// chunk. The pair of quotes RFC2047DecodePair wraps an unquoted value in costs the detour
	// but changes nothing there.
	if !strings.Contains(decoded, `\`) && strings.Count(decoded, `"`) == strings.Count(p, `"`) {
		return decoded
	}
	return decodeRFC2047Words(p, decoded)
}

// decodeRFC2047Words decodes the encoded words of parameter chunk p one at a time, leaving a
// word in place as described in decodeRFC2047Param. fallback is the result of decoding the
// chunk whole, for when no word needs keeping after all.
func decodeRFC2047Words(p, fallback string) string {
	segs := splitEncodedWords(p)
	// Encoded words before the first text that is not linear whitespace are the chunk's structure.
	structural, keep := true, false
	quoted := strings.Contains(p, `"`)
	for i := range segs {
		if !segs[i].word {
			structural = structural && isLinearWhitespace(segs[i].text)
			continue
		}
		switch {
		case strings.Contains(segs[i].decoded, `"`) && (quoted || !structural):
			// The quote would be loose in the chunk. A structural word may bring the quotes
			// of the value it stands for, but only into a chunk that had none.
			keep = true
		case !structural && strings.Contains(segs[i].decoded, `\`):
			keep = true
		default:
			segs[i].decode = true
		}
	}
	if !keep {
		return fallback
	}

	var b strings.Builder
	changed := false
	for _, seg := range segs {
		switch {
		case seg.decode:
			b.WriteString(seg.decoded)
			changed = true
		case seg.word && strings.ContainsAny(seg.text, `\"`):
			// The surface of a word left in a quoted-string is still quoted-string content, and
			// the parser would read a lone backslash in it, which Go's Q encoder leaves as is,
			// as a quoted-pair escape before the final decode. Carry the text in a B-encoded word
			// instead, whose surface has no such characters.
			b.WriteString(bEncodeWord(coding.RFC2047Decode(unescapeWordSurface(seg.text))))
			changed = true
		default:
			b.WriteString(seg.text)
		}
	}
	if !changed {
		return p
	}
	return coding.QuotePairValue(b.String())
}

// encodedWordSegment is one piece of a header string as split by splitEncodedWords: a run of
// text, or an encoded word with its decoded text.
type encodedWordSegment struct {
	text    string // the text, or the encoded word itself
	decoded string // the decoded text of the encoded word

	word   bool
	decode bool // set by decodeRFC2047Words: decode in place, not leave for the final decode
}

// encodedWordRe matches a well-formed RFC 2047 encoded word at the start of a string. The word
// ends at the first "?=", as in Go's mime.WordDecoder.
var encodedWordRe = regexp.MustCompile(`^=\?[^?\s]+\?[bBqQ]\?[^?\s]*\?=`)

// splitEncodedWords splits s into runs of text and encoded words. Only an encoded word that
// decodes counts as one; anything else is text. Linear whitespace between two encoded words is
// not returned, as decoders join adjacent words, and the "=" of a quoted pair ("\=") cannot open
// a word.
func splitEncodedWords(s string) []encodedWordSegment {
	if !strings.Contains(s, "=?") {
		return []encodedWordSegment{{text: s}}
	}

	var segs []encodedWordSegment
	start := 0 // start of the current run of text
	lastWord := false
	for i := 0; i < len(s); {
		switch {
		case s[i] == '\\' && i+1 < len(s) && isQuotableSpecial(s[i+1]):
			// A quoted pair. Its escaped "=" cannot open an encoded word.
			i += 2
			continue
		case s[i] == '=' && strings.HasPrefix(s[i:], "=?"):
			m := encodedWordRe.FindString(s[i:])
			decoded := ""
			if m != "" {
				decoded = coding.RFC2047Decode(m)
			}
			if m == "" || decoded == m {
				break // not an encoded word, or not one that decodes
			}
			text := s[start:i]
			if lastWord && isLinearWhitespace(text) {
				text = ""
			}
			if text != "" {
				segs = append(segs, encodedWordSegment{text: text})
			}
			segs = append(segs, encodedWordSegment{text: m, decoded: decoded, word: true})
			start = i + len(m)
			i = start
			lastWord = true
			continue
		}
		i++
	}
	if rest := s[start:]; rest != "" {
		segs = append(segs, encodedWordSegment{text: rest})
	}
	return segs
}

// literalValue returns the text that the value built by consumeParam stands for, for an RFC 2047
// encoded word to carry. A backslash before a special character is a quoted-pair escape and is
// dropped, as Go's mime package drops it; any other backslash is literal. An encoded word in the
// value stands for its decoded text, taken as is: the word carries literal text, not
// quoted-string syntax.
func literalValue(s string) string {
	segs := splitEncodedWords(s)
	if len(segs) < 2 {
		return unescapeQuotedPairs(s)
	}

	var b strings.Builder
	for _, seg := range segs {
		if seg.word {
			b.WriteString(seg.decoded)
			continue
		}
		b.WriteString(unescapeQuotedPairs(seg.text))
	}
	return b.String()
}

// consumeParam takes the the parameter part of a Content-Type header, returns a clean version of
// the first parameter (quoted as necessary), and the remainder of the parameter part of the
// Content-Type header.
//
// Given this this header:
//
//	`Content-Type: text/calendar; charset=utf-8; method=text/calendar`
//
// `consumeParams` should be given this part:
//
//	` charset=utf-8; method=text/calendar`
//
// And returns (first pass):
//
//	`consumed = "charset=utf-8;"`
//	`rest     = " method=text/calendar"`
//
// Capture the `consumed` value (to build a clean Content-Type header value) and pass the value of
// `rest` back to `consumeParam`. That second call will return:
//
//	`consumed = " method=\"text/calendar\""`
//	`rest     = ""`
//
// Again, use the value of `consumed` to build a clean Content-Type header value. Given that `rest`
// is empty, all of the parameters have been consumed successfully.
//
// If `consumed` is returned empty and `rest` is not empty, then the value of `rest` does not
// begin with a parsable parameter. This does not necessarily indicate a problem. For example,
// if there is trailing whitespace, it would be returned here.
func consumeParam(s string) (consumed, rest string) {
	i := strings.IndexByte(s, '=')
	if i < 0 {
		return "", s
	}

	// Write out parameter name.
	param := strings.Builder{}
	param.WriteString(s[:i+1])
	s = s[i+1:]

	value := strings.Builder{}
	valueQuotedOriginally := false
	valueQuoteAdded := false
	valueQuoteNeeded := false
	rfc2047Needed := false

	var r rune
findValueStart:
	for i, r = range s {
		switch r {
		case ' ', '\t':
			// Do not preserve leading whitespace.

		case '"':
			valueQuotedOriginally = true
			valueQuoteAdded = true
			valueQuoteNeeded = true
			param.WriteRune(r)

			break findValueStart

		case ';':
			if value.Len() == 0 {
				// Value was empty, return immediately.
				param.WriteString(`"";`)
				return param.String(), s[i+1:]
			}

			break findValueStart

		default:
			if r > 127 {
				rfc2047Needed = true
			}

			valueQuotedOriginally = false
			valueQuoteAdded = false
			value.WriteRune(r)

			break findValueStart
		}
	}

	quoteIfUnquoted := func() {
		if !valueQuoteNeeded {
			if !valueQuoteAdded {
				param.WriteByte('"')

				valueQuoteAdded = true
			}

			valueQuoteNeeded = true
		}
	}

	if len(s)-i < 1 {
		// Parameter value starts at the end of the string, make empty
		// quoted string to play nice with mime.ParseMediaType.
		param.WriteString(`""`)
	} else {
		// The beginning of the value is not at the end of the string.
		if slices.Contains([]byte{'(', ')', '<', '>', '@', ',', ':', '/', '[', ']', '?', '='}, s[0]) {
			quoteIfUnquoted()
		}

		_, runeLength := _utf8.DecodeRuneInString(s[i:])
		s = s[i+runeLength:]
		escaped := r == '\\'

	findValueEnd:
		for i, r = range s {
			if escaped {
				value.WriteRune(r)
				escaped = false
				continue
			}

			switch r {
			case ';':
				if valueQuotedOriginally {
					// We're in a quoted string, so whitespace is allowed.
					value.WriteRune(r)
					break
				}

				// Otherwise, we've reached the end of an unquoted value.
				rest = s[i:]
				break findValueEnd

			case ' ', '\t':
				if valueQuotedOriginally {
					// We're in a quoted string, so whitespace is allowed.
					value.WriteRune(r)
					break
				}

				// This string contains whitespace, must be quoted.
				quoteIfUnquoted()
				value.WriteRune(r)

			case '"':
				if valueQuotedOriginally {
					// We're in a quoted value. This is the end of that value.
					rest = s[i:]
					break findValueEnd
				}

				quoteIfUnquoted()
				value.WriteByte('\\')
				value.WriteRune(r)

			case '\\':
				if i < len(s)-1 {
					// If next char is present, escape it with backslash.
					value.WriteRune(r)
					escaped = true
					quoteIfUnquoted()
				}

			case '(', ')', '<', '>', '@', ',', ':', '/', '[', ']', '?', '=':
				quoteIfUnquoted()
				fallthrough

			default:
				if r > 127 {
					rfc2047Needed = true
				}
				value.WriteRune(r)
			}
		}
	}

	if value.Len() > 0 {
		// Convert whole value to RFC2047 if it contains forbidden characters (ASCII > 127)
		val := value.String()
		if rfc2047Needed {
			// The encoded word carries the literal text the value stands for; that text is
			// not unescaped or decoded again.
			val = mime.BEncoding.Encode(utf8, literalValue(val))
			// RFC 2047 must be quoted
			quoteIfUnquoted()
		}

		// Write the value
		param.WriteString(val)
	}

	// Add final quote if required
	if valueQuoteNeeded {
		param.WriteByte('"')
	}

	// Write last parsed char if any
	if rest != "" {
		if rest[0] != '"' {
			// When last char is quote, valueQuotedOriginally is surely true and the quote was already written.
			// Otherwise output the character (; for example)
			param.WriteByte(rest[0])
		}

		// Focus the rest of the string
		rest = rest[1:]
	}

	return param.String(), rest
}

// unescapeQuotedPairs drops the backslash of each quoted-pair escape in s, so that the
// encoded-word carries the literal text. Only escapes of characters that must be quoted
// (RFC 2045 tspecials plus the backslash itself) are removed; a backslash before any other
// character is kept, because it was a literal one. Go's own media type parser applies the
// same rule, since MSIE sends unescaped Windows paths such as "C:\dev\go\foo.txt".
func unescapeQuotedPairs(s string) string {
	return dropBackslashEscapes(s, isQuotableSpecial)
}

// unescapeWordSurface reads the surface of an encoded word that was left inside a quoted-string,
// where it is still quoted-string content: the escapes a correct encoder writes, of the backslash
// and of the double quote, are undone. A lone backslash is literal, as it is in the unescaped
// Windows paths of MSIE; Go's Q encoder leaves one in a word's surface as is.
func unescapeWordSurface(s string) string {
	return dropBackslashEscapes(s, func(c byte) bool { return c == '\\' || c == '"' })
}

// dropBackslashEscapes drops the backslash of each \\c pair in s for which escapable(c) holds,
// consuming both bytes of the pair so that a backslash following an escaped one is not taken as
// the start of another pair. Any other backslash is literal.
func dropBackslashEscapes(s string, escapable func(byte) bool) string {
	if !strings.Contains(s, `\`) {
		return s
	}

	clean := strings.Builder{}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && escapable(s[i+1]) {
			clean.WriteByte(s[i+1])
			i++
			continue
		}
		clean.WriteByte(s[i])
	}

	return clean.String()
}

// isLinearWhitespace reports whether s is made only of the whitespace decoders drop between two
// adjacent encoded words, as RFC 2047 section 6.2 has them joined.
func isLinearWhitespace(s string) bool {
	return strings.Trim(s, " \t\r\n") == ""
}

// bEncodeWord returns s as a single RFC 2047 B-encoded word. Unlike mime.BEncoding.Encode, it
// encodes plain ASCII too: a backslash or a double quote in it must not reach the header as is.
func bEncodeWord(s string) string {
	return "=?utf-8?b?" + base64.StdEncoding.EncodeToString([]byte(s)) + "?="
}

// isQuotableSpecial reports whether c is a tspecial, that is a character that may only
// appear in a parameter value when escaped or quoted. This is the set that consumeParam
// quotes, and the set that Go's own media type parser unescapes.
func isQuotableSpecial(c byte) bool {
	return strings.IndexByte("()<>@,;:\\\"/[]?=", c) >= 0
}

// fixUnquotedSpecials as defined in RFC 2045, section 5.1:
// https://tools.ietf.org/html/rfc2045#section-5.1
func fixUnquotedSpecials(s string) string {
	idx := strings.IndexByte(s, ';')
	if idx < 0 || idx == len(s) {
		// No parameters
		return s
	}

	clean := strings.Builder{}
	clean.WriteString(s[:idx+1])
	s = s[idx+1:]

	for len(s) > 0 {
		var consumed string
		consumed, s = consumeParam(s)

		if len(consumed) == 0 {
			clean.WriteString(s)
			return clean.String()
		}

		clean.WriteString(consumed)
	}

	return clean.String()
}

// fixUnescapedQuotes inspects for unescaped quotes inside of a quoted string and escapes them
//
//	Input:  application/rtf; charset=iso-8859-1; name=""V047411.rtf".rtf"
//	Output: application/rtf; charset=iso-8859-1; name="\"V047411.rtf\".rtf"
func fixUnescapedQuotes(hvalue string) string {
	params := stringutil.SplitAfterUnquoted(hvalue, ';', '"')
	sb := &strings.Builder{}

	for i := 0; i < len(params); i++ {
		// Inspect for "=" byte.
		eq := strings.IndexByte(params[i], '=')
		if eq < 0 {
			// No "=", must be the content-type or a comment.
			sb.WriteString(params[i])
			continue
		}
		sb.WriteString(params[i][:eq])
		param := params[i][eq:]
		startingQuote := strings.IndexByte(param, '"')
		closingQuote := strings.LastIndexByte(param, '"')

		// Opportunity to exit early if there are no quotes.
		if startingQuote < 0 && closingQuote < 0 {
			// This value is not quoted, write the value and carry on.
			sb.WriteString(param)
			continue
		}

		// Check if only one quote was found in the string.
		if closingQuote == startingQuote {
			// Append the next chunk of params here in case of a semicolon mid string.
			if len(params) > i+1 {
				param = fmt.Sprintf("%s%s", param, params[i+1])
			}
			closingQuote = strings.LastIndexByte(param, '"')
			i++
			if closingQuote == startingQuote {
				sb.WriteString("=\"\"")
				return sb.String()
			}
		}

		// Write the k/v separator back in along with everything up until the first quote.
		sb.WriteByte('=')
		sb.WriteByte('"') // Starting quote
		sb.WriteString(param[1:startingQuote])

		// Get the value, less the outer quotes.
		rest := param[closingQuote+1:]

		// If there is stuff after the last quote then we should escape the first quote.
		if len(rest) > 0 && rest != ";" {
			sb.WriteString("\\\"")
		}

		param = param[startingQuote+1 : closingQuote]
		escaped := false
		for strIdx := range []byte(param) {
			switch param[strIdx] {
			case '"':
				// We are inside of a quoted string, so lets escape this guy if it isn't already escaped.
				if !escaped {
					sb.WriteByte('\\')
					escaped = false
				}
				sb.WriteByte(param[strIdx])
			case '\\':
				// Something is getting escaped, a quote is the only char that needs
				// this, so lets assume the following char is a double-quote.
				escaped = true
				sb.WriteByte('\\')
			default:
				escaped = false
				sb.WriteByte(param[strIdx])
			}
		}

		// If there is stuff after the last quote then we should escape the last quote, apply the
		// rest and terminate with a quote.
		switch rest {
		case ";":
			sb.WriteByte('"')
			sb.WriteString(rest)
		case "":
			sb.WriteByte('"')
		default:
			sb.WriteByte('\\')
			sb.WriteByte('"')
			sb.WriteString(rest)
			sb.WriteByte('"')
		}
	}

	return sb.String()
}

// fixNewlines replaces \n with a space and removes \r
func fixNewlines(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", "")
	return value
}

// removeTrailingHTMLTags removes an unexpected HTML tags at the end of media type.
func removeTrailingHTMLTags(value string) string {
	tagStart := 0
	closeTags := 0

loop:
	for i := len(value) - 1; i > 0; i-- {
		c := value[i]
		switch c {
		case '"':
			if closeTags == 0 { // quotes started outside the tag, aborting
				break loop
			}
		case '>':
			closeTags++
		case '<':
			closeTags--
			if closeTags == 0 {
				tagStart = i
			}
		}
	}

	if tagStart != 0 {
		return value[0:tagStart]
	}

	return value
}

func removeTypeSpecials(value string) string {
	for _, r := range []string{"(", ")", "<", ">", "@", ",", ":", "\\", "\"", "[", "]", "?", "="} {
		value = strings.ReplaceAll(value, r, "")
	}

	return value
}
