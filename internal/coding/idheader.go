package coding

import (
	"fmt"
	"net/url"
	"strings"
)

// FromIDHeader decodes a Content-ID or Message-ID header value (RFC 2392) into a utf-8 string.
// Example: "<foo%3fbar%20baz>" becomes "foo?bar baz".  A plus sign stands for itself.
func FromIDHeader(v string) string {
	if v == "" {
		return v
	}
	v = strings.TrimLeft(v, "<")
	v = strings.TrimRight(v, ">")
	if r, err := url.PathUnescape(v); err == nil {
		v = r
	}
	return v
}

// ToIDHeader encodes a Content-ID or Message-ID header value (RFC 2392) from a utf-8 string.
// Characters that are allowed in an ID (atext in RFC 5322, dot and at sign) are written as they are,
// because other mail clients compare the header with the ID in a cid URL literally. The exception is
// the percent sign, which FromIDHeader reads as the start of an escape.
func ToIDHeader(v string) string {
	b := strings.Builder{}
	b.WriteByte('<')
	for i := 0; i < len(v); i++ {
		c := v[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			strings.IndexByte("!#$&'*+-/=?^_`{|}~.@", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	b.WriteByte('>')
	return b.String()
}
