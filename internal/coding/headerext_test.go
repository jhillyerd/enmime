package coding

import (
	"testing"
)

func TestDecodePlainPassthrough(t *testing.T) {
	var ttable = []string{
		"Test",
		"Testing One two 3 4",
	}

	for _, in := range ttable {
		t.Run(in, func(t *testing.T) {
			got := DecodeExtHeader(in)
			if got != in {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", in, got, in)
			}
		})
	}
}

func TestDecodeFailurePassthrough(t *testing.T) {
	var ttable = []struct {
		label, in string
	}{
		{
			label: "Newline detection & abort",
			in:    "=?US\nASCII?Q?Keith_Moore?=",
		},
		{
			label: "Carriage return detection & abort",
			in:    "=?US-ASCII?\r?Keith_Moore?=",
		},
		{
			label: "Invalid termination",
			in:    "=?US-ASCII?Q?Keith_Moore?!",
		},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.in {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.in)
			}
		})
	}
}

func TestDecodeAsciiB64(t *testing.T) {
	var ttable = []struct {
		in, want string
	}{
		// Simple ASCII quoted-printable encoded word
		{"=?US-ASCII?B?SGVsbG8gV29ybGQ=?=", "Hello World"},
		// Abutting a MIME header comment is legal
		{"(=?US-ASCII?B?SGVsbG8gV29ybGQ=?=)", "(Hello World)"},
		// The entire header does not need to be encoded
		{"(Prefix =?US-ASCII?B?SGVsbG8gV29ybGQ=?=)", "(Prefix Hello World)"},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.want {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestDecodeAsciiQ(t *testing.T) {
	var ttable = []struct {
		in, want string
	}{
		// Simple ASCII QP encoded word
		{"=?US-ASCII?Q?Keith_Moore?=", "Keith Moore"},
		// Abutting a MIME header comment is legal
		{"(=?US-ASCII?Q?Keith_Moore?=)", "(Keith Moore)"},
		// The entire header does not need to be encoded
		{"(Keith =?US-ASCII?Q?Moore?=)", "(Keith Moore)"},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.want {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

// Spacing rules from RFC 2047
func TestDecodeSpacing(t *testing.T) {
	var ttable = []struct {
		in, want string
	}{
		{"(=?ISO-8859-1?Q?a?=)", "(a)"},
		{"(=?ISO-8859-1?Q?a?= b)", "(a b)"},
		{"(=?ISO-8859-1?Q?a?= =?ISO-8859-1?Q?b?=)", "(ab)"},
		{"(=?ISO-8859-1?Q?a?=  =?ISO-8859-1?Q?b?=)", "(ab)"},
		{"(=?ISO-8859-1?Q?a?=\r\n  =?ISO-8859-1?Q?b?=)", "(ab)"},
		{"(=?ISO-8859-1?Q?a_b?=)", "(a b)"},
		{"(=?ISO-8859-1?Q?a?= =?ISO-8859-2?Q?_b?=)", "(a b)"},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.want {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

// Test some different character sets
func TestDecodeCharsets(t *testing.T) {
	var ttable = []struct {
		in, want string
	}{
		{"=?utf-8?q?abcABC_=24_=c2=a2_=e2=82=ac?=", "abcABC $ \u00a2 \u20ac"},
		{"=?iso-8859-1?q?#=a3_c=a9_r=ae_u=b5?=", "#\u00a3 c\u00a9 r\u00ae u\u00b5"},
		{"=?big5?q?=a1=5d_=a1=61_=a1=71?=", "\uff08 \uff5b \u3008"},
		// GB18030 text labeled as GB2312: https://github.com/jhillyerd/enmime/issues/338
		{
			"=?GB2312?B?gzD+MIMziTmDMu4zIIMy4zGDNfozoaRIVEMggzW+OIM2jzGDNoU2gzOXNYMw2zEggjfoMII30jM=?=",
			"법원에 애플·HTC 특허합의문 공개",
		},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.want {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestDecodeLanguage(t *testing.T) {
	var ttable = []struct {
		in, want string
	}{
		// RFC 2231 section 5 allows a language after the charset of an encoded word
		{"=?UTF-8*en?Q?Keith_Moore?=", "Keith Moore"},
		{"=?US-ASCII*EN?B?SGVsbG8gV29ybGQ=?=", "Hello World"},
		{"=?iso-8859-1*fr?q?caf=e9?=", "caf\u00e9"},
		// A language tag may have multiple segments
		{"=?UTF-8*en-US?Q?Keith_Moore?=", "Keith Moore"},
		// Malformed language tags leave the word encoded
		{"=?UTF-8*?Q?Keith_Moore?=", "=?UTF-8*?Q?Keith_Moore?="},
		{"=?UTF-8*bad*extra?Q?Keith_Moore?=", "=?UTF-8*bad*extra?Q?Keith_Moore?="},
	}

	for _, tt := range ttable {
		t.Run(tt.in, func(t *testing.T) {
			got := DecodeExtHeader(tt.in)
			if got != tt.want {
				t.Errorf("DecodeExtHeader(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRfc2047Decode(t *testing.T) {
	var ttable = []struct {
		label, in, want string
	}{
		{"pass through", "plain text", "plain text"},
		{"quoted", "=?US-ASCII?q?Hello=20World?=", "Hello World"},
		{"base64", "=?US-ASCII?b?SGVsbG8gV29ybGQ=?=", "Hello World"},
		{"nested qp+b64", "=?utf-8?b?PT9VUy1BU0NJST9xP0hlbGxvPTIwV29ybGQ/PQ==?=", "Hello World"},
		// https://github.com/jhillyerd/enmime/issues/363
		{
			"decoded equals sign",
			"=?UTF-8?Q?s=3Dgreen;d=3Ddomain;i=3Dsender+=C3=A4@domain?=",
			"s=green;d=domain;i=sender+\u00e4@domain",
		},
	}

	for _, tt := range ttable {
		t.Run(tt.label, func(t *testing.T) {
			got := RFC2047Decode(tt.in)
			if got != tt.want {
				t.Errorf("RFC2047Decode(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRfc2047DecodeBrokenWord(t *testing.T) {
	var ttable = []struct {
		label, in, want string
	}{
		{
			label: "padding, space in text",
			in:    "=?UTF-8?B?UmVjaG51 bmc=?= Nr. 42 vom 3. Mai",
			want:  "Rechnung Nr. 42 vom 3. Mai",
		},
		{
			label: "no padding, space in text",
			in:    "=?UTF-8?B?SG kh?= Nr. 42 vom 3. Mai",
			want:  "Hi! Nr. 42 vom 3. Mai",
		},
		{
			label: "two words with padding",
			in:    "=?UTF-8 ?B?SGk=?= to =?UTF-8 ?B?Qm9i?= and me",
			want:  "Hi to Bob and me",
		},
		{
			label: "two words without padding",
			in:    "=?UTF-8 ?B?SGkh?= to =?UTF-8? B?Qm9i?= and me",
			want:  "Hi! to Bob and me",
		},
		{
			label: "folded inside the word",
			in:    "=?UTF-8?B?UmVjaG51\r\n bmc=?= Nr. 42 vom 3. Mai",
			want:  "Rechnung Nr. 42 vom 3. Mai",
		},
		{
			label: "equals and question marks in plain text",
			in:    "a = b? =?UTF-8 ?B?SGkh?= c = d? yes",
			want:  "a = b? Hi! c = d? yes",
		},
		{
			label: "space in broken Q word",
			in:    "=?UTF-8 ?Q?Hi there?= to you",
			want:  "Hithere to you",
		},
		{
			label: "space in intact Q word",
			in:    "=?UTF-8?Q?Hi there?= to you",
			want:  "Hi there to you",
		},
		{
			label: "space in intact Q word after a broken word",
			in:    "=?UTF-8? B?SGkh?= and =?UTF-8?Q?Hi there?= to you",
			want:  "Hi! and Hi there to you",
		},
		{
			label: "intact words",
			in:    "=?UTF-8?B?SGk=?= to =?UTF-8?Q?Bob_B?= and me",
			want:  "Hi to Bob B and me",
		},
		{
			label: "unterminated word",
			in:    "=?UTF-8?B?SGk to you and me",
			want:  "=?UTF-8?B?SGktoyouandme",
		},
		{
			label: "unterminated word, equals in text",
			in:    "=?UTF-8?B?SGk?? and a = b",
			want:  "=?UTF-8?B?SGk??anda=b",
		},
		{
			label: "unterminated word at the end",
			in:    "Hello to =?UTF-8?B?SGk=",
			want:  "Hello to =?UTF-8?B?SGk=",
		},
		{
			label: "plain text",
			in:    "is a = b ?B? or c = d ? yes",
			want:  "is a = b ?B? or c = d ? yes",
		},
	}

	for _, tt := range ttable {
		t.Run(tt.label, func(t *testing.T) {
			got := RFC2047Decode(tt.in)
			if got != tt.want {
				t.Errorf("RFC2047Decode(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRfc2047DecodePair(t *testing.T) {
	var ttable = []struct {
		label, in, want string
	}{
		{"pass through", "name=plain", "name=plain"},
		{"no equals sign", "=?US-ASCII?q?Hello=20World?=", "Hello World"},
		{"adds quotes", "=?utf-8?b?bmFtZT1ow6ZsbG8gd29ybGQ=?=", "name=\"h\u00e6llo world\""},
		{"keeps quotes", "=?utf-8?q?name=3D=22hello=22?=", `name="hello"`},
	}

	for _, tt := range ttable {
		t.Run(tt.label, func(t *testing.T) {
			got := RFC2047DecodePair(tt.in)
			if got != tt.want {
				t.Errorf("RFC2047DecodePair(%q) == %q, want: %q", tt.in, got, tt.want)
			}
		})
	}
}
