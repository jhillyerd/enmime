package mediatype

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestFixMangledMediaType(t *testing.T) {
	testCases := []struct {
		input   string
		sep     rune
		want    string
		options ParseOptions
	}{
		{
			input: "",
			sep:   ';',
			want:  "",
		},
		{
			input: `text/HTML; charset=UTF-8; format=flowed; content-transfer-encoding: 7bit=`,
			sep:   ';',
			want:  "text/HTML; charset=UTF-8; format=flowed",
		},
		{
			input: "text/html;charset=",
			sep:   ';',
			want:  "text/html;charset=",
		},
		{
			input: "text/;charset=",
			sep:   ';',
			want:  "text/plain;charset=",
		},
		{
			input: "multipart/;charset=",
			sep:   ';',
			want:  "multipart/mixed;charset=",
		},
		{
			input: "text/plain;",
			sep:   ';',
			want:  "text/plain",
		},
		{
			// Removes empty parameters.
			input: `image/png; name="abc.png"; =""`,
			sep:   ';',
			want:  `image/png; name="abc.png"`,
		},
		{
			// Removes empty parameters in the middle
			input: `text/html; =""; charset=""`,
			sep:   ';',
			want:  `text/html; charset=""`,
		},
		{
			input: "application/octet-stream;=?UTF-8?B?bmFtZT0iw7DCn8KUwoo=?=You've got a new voice miss call.msg",
			sep:   ';',
			want:  "application/octet-stream;name=\"ð\u009f\u0094\u008aYou've got a new voice miss call.msg\"",
		},
		{
			input: `application/; name="Voice message from =?UTF-8?B?4piOICsxIDI1MS0yNDUtODA0NC5tc2c=?=";`,
			sep:   ';',
			want:  `application/octet-stream; name="Voice message from ☎ +1 251-245-8044.msg"`,
		},
		{
			input: `application/pdf name="file.pdf"`,
			sep:   ' ',
			want:  `application/pdf;name="file.pdf"`,
		},
		{
			// Removes duplicate parameters.
			input: `one/two; name="file.two"; name="file.two"`,
			sep:   ';',
			want:  `one/two; name="file.two"`,
		},
		{
			// Removes duplicate parameters.
			input: `one/nosp;name="file.two"; name="file.two"`,
			sep:   ';',
			want:  `one/nosp;name="file.two"`,
		},
		{
			// Removes duplicate parameters.
			input: `one/; name="file.two"; name="file.two"`,
			sep:   ';',
			want:  `application/octet-stream; name="file.two"`,
		},
		{
			input: `application/octet-stream; =?UTF-8?B?bmFtZT3DsMKfwpTCii5tc2c=?=`,
			sep:   ' ',
			want:  "application/octet-stream;name=\"ð\u009f\u0094\u008a.msg\"",
		},
		{
			// Removes duplicate parameters.
			input: `one/two name="file.two" name="file.two"`,
			sep:   ' ',
			want:  `one/two;name="file.two"`,
		},
		{
			input: `; name="file.two"`,
			sep:   ';',
			want:  ctPlaceholder + `; name="file.two"`,
		},
		{
			input: `charset=binary; name="logoleft.jpg"`,
			sep:   ';',
			want:  `application/octet-stream; charset=binary; name="logoleft.jpg"`,
		},
		{
			input: `one/two;iso-8859-1`,
			sep:   ';',
			want:  `one/two;iso-8859-1=` + pvPlaceholder,
		},
		{
			input: `one/two; name="file.two"; iso-8859-1`,
			sep:   ';',
			want:  `one/two; name="file.two"; iso-8859-1=` + pvPlaceholder,
		},
		{
			input: `one/two; ; name="file.two"`,
			sep:   ';',
			want:  `one/two; name="file.two"`,
		},
		{
			// Keeps a distinct param whose name is a suffix of an earlier
			// one (previously dropped by the substring match) (#162).
			input: `application/octet-stream; filename="a.txt"; name="b.txt"`,
			sep:   ';',
			want:  `application/octet-stream; filename="a.txt"; name="b.txt"`,
		},
		{
			// Keeps a distinct param whose "key=" appears inside an earlier
			// param's value (#162).
			input: `text/plain; note="size=5"; size="10"`,
			sep:   ';',
			want:  `text/plain; note="size=5"; size="10"`,
		},
		{
			// Duplicate param names are case-insensitive (RFC 2045 §5.1).
			input: `text/plain; name="x"; NAME="y"`,
			sep:   ';',
			want:  `text/plain; name="x"`,
		},

		// remove extra content type parts
		{
			input: `application/pdf/.pdf; name=1337.pdf`,
			sep:   ';',
			want:  `application/pdf; name=1337.pdf`,
		},
		{
			input: `application/pdf/pdf/pdf; name=1337.pdf`,
			sep:   ';',
			want:  `application/pdf; name=1337.pdf`,
		},
		// invalid media type characters
		{
			input: `text/html>`,
			sep:   ';',
			want:  `text/html>`,
		},
		// invalid media type characters with stripping invalid characters sanitation enabled
		{
			input:   `text/html>`,
			sep:     ';',
			want:    `text/html`,
			options: ParseOptions{StripMediaTypeInvalidCharacters: true},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got := fixMangledMediaType(tc.input, tc.sep, tc.options)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// fixMangledMediaType must build its result in linear time and memory: appending each parameter
// to a string copies everything before it, which made headers with many parameters quadratic.
func TestFixMangledMediaTypeManyParams(t *testing.T) {
	const n = 10000
	var sb strings.Builder
	sb.WriteString("text/plain")
	for i := range n {
		fmt.Fprintf(&sb, "; p%05d=v", i)
	}
	input := sb.String()

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	got := fixMangledMediaType(input, ';', ParseOptions{})
	runtime.ReadMemStats(&after)

	if got != input {
		t.Fatalf("got %d bytes, want the %d byte input unchanged", len(got), len(input))
	}
	allocated := after.TotalAlloc - before.TotalAlloc
	if limit := uint64(64 * len(input)); allocated > limit {
		t.Errorf("allocated %d bytes for a %d byte header, want at most %d", allocated, len(input), limit)
	}
}

func TestFixUnquotedSpecials(t *testing.T) {
	testCases := []struct {
		input, want string
	}{
		{
			input: "",
			want:  "",
		},
		{
			input: "application/octet-stream",
			want:  "application/octet-stream",
		},
		{
			input: "application/octet-stream;",
			want:  "application/octet-stream;",
		},
		{
			input: `application/octet-stream; param1="value1"`,
			want:  `application/octet-stream; param1="value1"`,
		},
		{
			input: `application/octet-stream; param1="value1"\`,
			want:  `application/octet-stream; param1="value1"\`,
		},
		{
			input: "application/octet-stream; param1=value1",
			want:  "application/octet-stream; param1=value1",
		},
		{
			input: `application/octet-stream; param1=value1\`,
			want:  "application/octet-stream; param1=value1",
		},
		{
			input: `application/octet-stream; param1=value1\"`,
			want:  `application/octet-stream; param1="value1\""`,
		},
		{
			input: `application/octet-stream; param1=value"1"`,
			want:  `application/octet-stream; param1="value\"1\""`,
		},
		{
			input: `application/octet-stream; param1="value\"1\""`,
			want:  `application/octet-stream; param1="value\"1\""`,
		},
		{
			// Do not preserve unqoted whitespace.
			input: "application/octet-stream; param1= value1",
			want:  "application/octet-stream; param1=value1",
		},
		{
			// Do not preserve unqoted whitespace.
			input: "application/octet-stream; param1=\tvalue1",
			want:  "application/octet-stream; param1=value1",
		},
		{
			input: `application/octet-stream; param1="value1;"`,
			want:  `application/octet-stream; param1="value1;"`,
		},
		{
			input: `application/octet-stream; param1="value1;2.txt"`,
			want:  `application/octet-stream; param1="value1;2.txt"`,
		},
		{
			input: `application/octet-stream; param1="value 1"`,
			want:  `application/octet-stream; param1="value 1"`,
		},
		{
			// Preserve quoted whitespace.
			input: `application/octet-stream; param1=" value 1"`,
			want:  `application/octet-stream; param1=" value 1"`,
		},
		{
			// Preserve quoted whitespace.
			input: "application/octet-stream; param1=\"\tvalue 1\"",
			want:  "application/octet-stream; param1=\"\tvalue 1\"",
		},
		{
			// Preserve quoted whitespace.
			input: "application/octet-stream; param1=\"value\t1\"",
			want:  "application/octet-stream; param1=\"value\t1\"",
		},
		{
			input: `application/octet-stream; param1="value(1).pdf"`,
			want:  `application/octet-stream; param1="value(1).pdf"`,
		},
		{
			input: `application/octet-stream; param1=value(1).pdf`,
			want:  `application/octet-stream; param1="value(1).pdf"`,
		},
		{
			input: `application/octet-stream; param1=value(1).pdf; param2=value(2).pdf`,
			want:  `application/octet-stream; param1="value(1).pdf"; param2="value(2).pdf"`,
		},
		{
			input: "application/octet-stream; param1=value(1).pdf;\tparam2=value2.pdf;",
			want:  "application/octet-stream; param1=\"value(1).pdf\";\tparam2=value2.pdf;",
		},
		{
			input: `application/octet-stream; param1=value(1).pdf;param2=value2.pdf;`,
			want:  `application/octet-stream; param1="value(1).pdf";param2=value2.pdf;`,
		},
		{
			input: `application/octet-stream; param1=value/1`,
			want:  `application/octet-stream; param1="value/1"`,
		},
		{
			input: `multipart/alternative; boundary=?UOAwFjScLp1is-162467503201177404728935166502-`,
			want:  `multipart/alternative; boundary="?UOAwFjScLp1is-162467503201177404728935166502-"`,
		},
		{
			input: `text/HTML; charset="UTF-8Return-Path: bounce-810_HTML-1070564-43@example.com`,
			want:  `text/HTML; charset="UTF-8Return-Path: bounce-810_HTML-1070564-43@example.com"`,
		},
		{
			input: `text/html;charset=`,
			want:  `text/html;charset=""`,
		},
		{
			input: `text/html; charset=; format=flowed`,
			want:  `text/html; charset=""; format=flowed`,
		},
		{
			input: `text/html;charset="`,
			want:  `text/html;charset=""`,
		},
		{
			// Check unquoted 8bit is encoded
			input: `application/msword;name=管理.doc`,
			want:  `application/msword;name="=?utf-8?b?566h55CGLmRvYw==?="`,
		},
		{
			// Check mix of ascii and unquoted 8bit is encoded
			input: `application/msword;name=15管理.doc`,
			want:  `application/msword;name="=?utf-8?b?MTXnrqHnkIYuZG9j?="`,
		},
		{
			// Check quoted 8bit is encoded
			input: `application/msword;name="15管理.doc"`,
			want:  `application/msword;name="=?utf-8?b?MTXnrqHnkIYuZG9j?="`,
		},
		{
			// Check quoted 8bit with missing closing quote is encoded
			input: `application/msword;name="15管理.doc`,
			want:  `application/msword;name="=?utf-8?b?MTXnrqHnkIYuZG9j?="`,
		},
		{
			// Trailing quote without starting quote is considered as part of param text for simplicity
			input: `application/msword;name=15管理.doc"`,
			want:  `application/msword;name="=?utf-8?b?MTXnrqHnkIYuZG9jIg==?="`,
		},
		{
			// Invalid UTF-8 sequence does not cause any fatal error
			input: "application/msword;name=\xe2\x28\xa1.doc",
			want:  `application/msword;name="=?utf-8?b?77+9KO+/vS5kb2M=?="`,
		},
		{
			// Value with spaces is surrounded with quotes.
			input: `text/plain; name=Untitled document.txt`,
			want:  `text/plain; name="Untitled document.txt"`,
		},
		{
			// Value with spaces is surrounded with quotes.
			input: `text/plain; name=Untitled document.txt; disposition=inline`,
			want:  `text/plain; name="Untitled document.txt"; disposition=inline`,
		},
		{
			// Escaped character at the beginning of param.
			input: `application/pdf; name=\"pdf\"pdf\"`,
			want:  `application/pdf; name="\"pdf\"pdf\""`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got := fixUnquotedSpecials(tc.input)
			if got != tc.want {
				t.Errorf("\ngot  : %s\nwant : %s\ninput: %s", got, tc.want, tc.input)
			}
		})
	}
}

func TestFixUnEscapedQuotes(t *testing.T) {
	testCases := []struct {
		input, want string
	}{
		{
			input: `application/rtf; charset=iso-8859-1; name=""V047411.rtf".rtf"`,
			want:  `application/rtf; charset=iso-8859-1; name="\"V047411.rtf\".rtf"`,
		},
		{
			input: `application/octet-stream; param1="`,
			want:  `application/octet-stream; param1=""`,
		},
		{
			input: `application/octet-stream; param1="\""`,
			want:  `application/octet-stream; param1="\""`,
		},
		{
			input: `application/rtf; charset=iso-8859-1; name=b"V047411.rtf".rtf`,
			want:  `application/rtf; charset=iso-8859-1; name="b\"V047411.rtf\".rtf"`,
		},
		{
			input: `application/rtf; charset=iso-8859-1; name="V047411.rtf".rtf`,
			want:  `application/rtf; charset=iso-8859-1; name="\"V047411.rtf\".rtf"`,
		},
		{
			input: `application/rtf; charset=iso-8859-1; name="V047411.rtf;".rtf`,
			want:  `application/rtf; charset=iso-8859-1; name="\"V047411.rtf;\".rtf"`,
		},
		{
			input: `application/rtf; charset=utf-8; name="žába.jpg"`,
			want:  `application/rtf; charset=utf-8; name="žába.jpg"`,
		},
		{
			input: `application/rtf; charset=utf-8; name=""žába".jpg"`,
			want:  `application/rtf; charset=utf-8; name="\"žába\".jpg"`,
		},
		{
			input: `multipart/mixed; boundary="aaa;bbb;ccc"`, // `;` inside quoted text, should ignore it
			want:  `multipart/mixed; boundary="aaa;bbb;ccc"`,
		},
		{
			input: `text/plain; name="foo\\"bar"`,
			want:  `text/plain; name="foo\\\"bar"`,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got := fixUnescapedQuotes(tc.input)
			if got != tc.want {
				t.Errorf("\ngot:  %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestParseMediaType(t *testing.T) {
	testCases := []struct {
		label  string            // Test case label.
		input  string            // Content type to parse.
		mtype  string            // Expected media type returned.
		params map[string]string // Expected params returned.
	}{
		{
			label:  "quoted 8bit value with escaped quote",
			input:  `attachment; filename="é\"b.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6kiYi50eHQ=?="},
		},
		{
			label:  "quoted 8bit value with escaped backslash",
			input:  `attachment; filename="é\\b.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcYi50eHQ=?="},
		},
		{
			// Literal backslashes, as sent unescaped by MSIE intranet mode, are not escapes
			// and must survive alongside the non-ASCII text.
			label:  "quoted 8bit value with unescaped Windows path",
			input:  `attachment; filename="é\dev\foo.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcZGV2XGZvby50eHQ=?="},
		},
		{
			// An escaped backslash followed by an escaped special consumes both bytes of
			// each pair, so the second backslash stays literal.
			label:  "quoted 8bit value with escaped backslash before special",
			input:  `attachment; filename="é\\@b.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcQGIudHh0?="},
		},
		{
			// Slash is a tspecial, so it is escaped by consumeParam and unescaped here.
			label:  "quoted 8bit value with escaped slash",
			input:  `attachment; filename="é\/x.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6kveC50eHQ=?="},
		},
		{
			// Backslashes inside an encoded word are literal text, not quoted-pair escapes,
			// so the encoded word must survive this pass intact for the final decode.
			label:  "encoded word carrying a literal backslash before a special",
			input:  `attachment; filename="=?utf-8?B?w6lcL3gudHh0?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?B?w6lcL3gudHh0?="},
		},
		{
			label:  "encoded word carrying a literal backslash before a letter",
			input:  `attachment; filename="=?utf-8?B?w6lcQmYudHh0?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?B?w6lcQmYudHh0?="},
		},
		{
			// A literal backslash in the raw text does not make the backslash inside the encoded
			// word an escape: the raw one stays, the payload is decoded as is (raw\devé\/x.txt).
			label:  "literal backslash before encoded word carrying one",
			input:  `attachment; filename="raw\dev=?utf-8?B?w6lcL3gudHh0?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": `raw\dev=?utf-8?B?w6lcL3gudHh0?=`},
		},
		{
			// Raw 8bit text forces the value through consumeParam's RFC 2047 encoding, which
			// must decode the encoded word itself rather than wrap it in the new encoded word
			// (pré\Bf.txt).
			label:  "8bit text before encoded word carrying a backslash",
			input:  `attachment; filename="pré=?utf-8?B?XEJmLnR4dA==?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?cHLDqVxCZi50eHQ=?="},
		},
		{
			// Same, with a quote in the payload: it ends up inside the new encoded word, where it
			// cannot break the quoting of the parameter (préhi").
			label:  "8bit text before encoded word carrying a quote",
			input:  `attachment; filename="pré=?utf-8?B?aGIi?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?cHLDqWhiIg==?="},
		},
		{
			// Adjacent encoded words are joined without the space between them, as the final
			// decode would join them (Hié\/x.txt).
			label:  "encoded word before encoded word carrying a backslash",
			input:  `attachment; filename="=?utf-8?B?SGk=?= =?utf-8?B?w6lcL3gudHh0?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "Hi=?utf-8?B?w6lcL3gudHh0?="},
		},
		{
			label:  "unquoted encoded word carrying a backslash",
			input:  `attachment; filename==?utf-8?B?w6lcL3gudHh0?=`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?B?w6lcL3gudHh0?="},
		},
		{
			// An escaped backslash in the raw text decodes to one, and the payload keeps its own
			// (é\é\/x.txt).
			label:  "escaped backslash before encoded word carrying one",
			input:  `attachment; filename="é\\=?utf-8?B?w6lcL3gudHh0?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcw6lcL3gudHh0?="},
		},
		{
			// A word standing for the whole pair is decoded whatever its text, as it is the
			// parameter's structure. The value is then raw text, with its quoted pairs (C:\file.txt).
			label:  "encoded whole pair with backslash in value",
			input:  `attachment; =?UTF-8?Q?name=3DC:=5Cfile.txt?=`,
			mtype:  "attachment",
			params: map[string]string{"name": `C:\file.txt`},
		},
		{
			label:  "encoded whole pair with 8bit quoted value",
			input:  `attachment; =?UTF-8?Q?filename=3D=22=C3=A9=5C=22b.txt=22?=`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6kiYi50eHQ=?="}, // é"b.txt
		},
		{
			// The same word, split over two adjacent encoded words as RFC 2047 section 6.2 has
			// long text split, reads the same: the value is header text, and its \/ is an escape.
			label:  "encoded whole pair split over adjacent words",
			input:  `attachment; =?UTF-8?Q?filename=3D?= =?UTF-8?Q?=C3=A9=5C=2Fx.txt?=`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6kveC50eHQ=?="}, // é/x.txt
		},
		{
			// Go's Q encoder leaves a backslash in a word's surface. Inside the quoted-string the
			// parser would read \/ as an escape before the final decode, so the word's text is
			// carried in a B-encoded word (é\/x.txt).
			label:  "Q-encoded word with a lone backslash in its surface",
			input:  `attachment; filename="=?utf-8?Q?=C3=A9\/x.txt?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcL3gudHh0?="},
		},
		{
			label:  "unquoted Q-encoded word with a lone backslash in its surface",
			input:  `attachment; filename==?utf-8?Q?=C3=A9\/x.txt?=`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?w6lcL3gudHh0?="},
		},
		{
			// A correct encoder escapes the backslashes and quotes of the surface, as Go's
			// mime.FormatMediaType does; those escapes are undone before the text is carried on
			// (a\b\@cé.txt).
			label:  "Q-encoded word with escaped backslashes in its surface",
			input:  `attachment; filename="=?utf-8?q?a\\b\\@c=C3=A9.txt?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?YVxiXEBjw6kudHh0?="},
		},
		{
			label:  "Q-encoded word with an escaped quote in its surface",
			input:  `attachment; filename="=?utf-8?q?a\"b=C3=A9.txt?="`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?YSJiw6kudHh0?="}, // a"bé.txt
		},
		{
			// An unquoted value has no quotes for the payload's to break, but the quotes added
			// around the decoded value would be. The word stays, and is quoted as any value.
			label:  "unquoted encoded word carrying a quote",
			input:  `attachment; filename==?utf-8?B?aGIi?=`,
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?B?aGIi?="}, // hb"
		},
		{
			// Only linear whitespace is dropped between adjacent encoded words; a non-breaking
			// space is text, as in Go's decoder (foo\u00a0bar\x.txt).
			label:  "non-breaking space between encoded words",
			input:  "attachment; filename=\"=?UTF-8?Q?foo?=\u00a0=?UTF-8?Q?bar=5Cx.txt?=\"",
			mtype:  "attachment",
			params: map[string]string{"filename": "=?utf-8?b?Zm9vwqBiYXJceC50eHQ=?="},
		},
		{
			label:  "basic filename",
			input:  "text/html; name=index.html",
			mtype:  "text/html",
			params: map[string]string{"name": "index.html"},
		},
		{
			label:  "quoted filename",
			input:  `text/html; name="index.html"`,
			mtype:  "text/html",
			params: map[string]string{"name": "index.html"},
		},
		{
			label:  "basic filename trailing separator",
			input:  "text/html; name=index.html;",
			mtype:  "text/html",
			params: map[string]string{"name": "index.html"},
		},
		{
			label:  "quoted filename trailing separator",
			input:  `text/html; name="index.html";`,
			mtype:  "text/html",
			params: map[string]string{"name": "index.html"},
		},
		{
			label:  "unclosed quoted filename",
			input:  `text/html; name="index.html`,
			mtype:  "text/html",
			params: map[string]string{"name": "index.html"},
		},
		{
			label:  "quoted filename with separator",
			input:  `text/html; name="index;a.html"`,
			mtype:  "text/html",
			params: map[string]string{"name": "index;a.html"},
		},
		{
			label:  "quoted separator mid-string",
			input:  `text/html; name="index;a.html"; hash=8675309`,
			mtype:  "text/html",
			params: map[string]string{"name": "index;a.html", "hash": "8675309"},
		},
		{
			label:  "with prefix whitespace",
			input:  `text/plain; charset= "UTF-8"; format=flowed`,
			mtype:  "text/plain",
			params: map[string]string{"charset": "UTF-8", "format": "flowed"},
		},
		{
			label:  "with double prefix whitespace",
			input:  `text/plain; charset = "UTF-8"; format=flowed`,
			mtype:  "text/plain",
			params: map[string]string{"charset": "UTF-8", "format": "flowed"},
		},
		{
			label:  "with postfix whitespace",
			input:  `text/plain; charset="UTF-8" ; format=flowed`,
			mtype:  "text/plain",
			params: map[string]string{"charset": "UTF-8", "format": "flowed"},
		},
		{
			label:  "with whitespace tab",
			input:  "text/plain; charset=\"UTF-8\"\t; format=flowed",
			mtype:  "text/plain",
			params: map[string]string{"charset": "UTF-8", "format": "flowed"},
		},
		{
			label:  "with newline and tab",
			input:  "text/plain; charset=\"UTF-8\"\n\t; format=flowed",
			mtype:  "text/plain",
			params: map[string]string{"charset": "UTF-8", "format": "flowed"},
		},
		{
			label:  "with newline and space",
			input:  "application/pdf; name=foo\n ; format=flowed",
			mtype:  "application/pdf",
			params: map[string]string{"name": "foo", "format": "flowed"},
		},
		{
			label:  "with more spaces",
			input:  "application/pdf; name=foo      ; format=flowed",
			mtype:  "application/pdf",
			params: map[string]string{"name": "foo", "format": "flowed"},
		},
		{
			label:  "with more tabs",
			input:  "application/pdf; name=foo \t\t; format=flowed",
			mtype:  "application/pdf",
			params: map[string]string{"name": "foo", "format": "flowed"},
		},
		{
			label:  "with more newlines",
			input:  "application/pdf; name=foo \n\n; format=flowed",
			mtype:  "application/pdf",
			params: map[string]string{"name": "foo", "format": "flowed"},
		},
		{
			label:  "unquoted with spaces",
			input:  "application/pdf; x-unix-mode=0644; name=File name with spaces.pdf",
			mtype:  "application/pdf",
			params: map[string]string{"x-unix-mode": "0644", "name": "File name with spaces.pdf"},
		},
		{
			label:  "Outlook-Logo with newlines",
			input:  `application/octet-stream; name="=?utf-8?B?T3V0bG9vay1Mb2dvCgpEZXNj?="`,
			mtype:  "application/octet-stream",
			params: map[string]string{"name": "Outlook-Logo  Desc"},
		},
		{
			label:  "remove HTML tag",
			input:  `text/html; charset="iso-8859-1"<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">`,
			mtype:  "text/html",
			params: map[string]string{"charset": "iso-8859-1"},
		},
		{
			label:  "ignore quoted HTML tag",
			input:  `multipart/alternative; boundary="<myboundary>"`,
			mtype:  "multipart/alternative",
			params: map[string]string{"boundary": "<myboundary>"},
		},
		{
			label:  "encoded equal sign",
			input:  "application/pdf; name=\"=?iso-8859-1?Q?key=3Dvalue?=\"",
			mtype:  "application/pdf",
			params: map[string]string{"name": "key=value"},
		},
		{
			label:  "distinct suffix-name param kept",
			input:  `application/octet-stream; filename="a.txt"; name="b.txt"`,
			mtype:  "application/octet-stream",
			params: map[string]string{"filename": "a.txt", "name": "b.txt"},
		},
		{
			label:  "distinct param whose key appears in earlier value kept",
			input:  `text/plain; note="size=5"; size="10"`,
			mtype:  "text/plain",
			params: map[string]string{"note": "size=5", "size": "10"},
		},
		{
			label:  "exact duplicate keeps first",
			input:  `text/plain; name="first"; name="second"`,
			mtype:  "text/plain",
			params: map[string]string{"name": "first"},
		},
		{
			label:  "case-insensitive duplicate keeps first",
			input:  `text/plain; name="x"; NAME="y"`,
			mtype:  "text/plain",
			params: map[string]string{"name": "x"},
		},
		{
			label:  "RFC 2231 multi-segment filename with euc-kr charset",
			input:  `attachment; filename*0*=euc-kr''%B0%B3; filename*1*=%2E%74%78%74`,
			mtype:  "attachment",
			params: map[string]string{"filename": "개.txt"},
		},
		{
			label:  "RFC 2231 multi-segment filename with us-ascii charset",
			input:  `attachment; filename*0*=us-ascii''hello; filename*1*=-world.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "hello-world.txt"},
		},
		{
			// An RFC 2047 encoded word inside a quoted parameter value whose payload
			// decodes to an embedded double-quote must stay encoded, so the quoting
			// structure of the value (and following parameters) is not destroyed.
			// DecodeExtHeader decodes it later, per parameter.
			// https://github.com/jhillyerd/enmime/issues/384
			label: "encoded-word filename containing quote keeps trailing params separate",
			input: `attachment; filename="=?utf-8?B?6riI7KeA66y47J6QIi5wZGY=?="; size=8759; creation-date="Tue, 02 Dec 2025 04:34:59 GMT"; modification-date="Tue, 02 Dec 2025 04:34:59 GMT"`,
			mtype: "attachment",
			params: map[string]string{
				"filename":          "=?utf-8?B?6riI7KeA66y47J6QIi5wZGY=?=",
				"size":              "8759",
				"creation-date":     "Tue, 02 Dec 2025 04:34:59 GMT",
				"modification-date": "Tue, 02 Dec 2025 04:34:59 GMT",
			},
		},
		{
			// An ASCII filename whose encoded payload contains a quote is treated the same
			// way: non-ASCII is not the trigger, the embedded quote is.
			label: "ASCII encoded-word filename containing quote",
			input: `attachment; filename="=?utf-8?B?ZmlsZW5hbWUiLnBkZg==?="; size=8759`,
			mtype: "attachment",
			params: map[string]string{
				"filename": "=?utf-8?B?ZmlsZW5hbWUiLnBkZg==?=",
				"size":     "8759",
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.label, func(t *testing.T) {
			mtype, params, _, err := Parse(tc.input)

			if err != nil {
				t.Errorf("got err %v, want nil", err)
				return
			}

			if mtype != tc.mtype {
				t.Errorf("mtype got %q, want %q", mtype, tc.mtype)
			}

			for k, v := range tc.params {
				if params[k] != v {
					t.Errorf("params[%q] got %q, want %q", k, params[k], v)
				}
				// Delete param to allow check for unexpected below.
				delete(params, k)
			}
			for pname := range params {
				t.Errorf("Found unexpected param: %q=%q", pname, params[pname])
			}
		})
	}
}

func TestRemoveTrailingHTMLTags(t *testing.T) {
	tests := map[string]struct {
		has  string
		want string
	}{
		"singe tag": {
			has:  `text/html; charset="iso-8859-1"<tag blah-blah-blah>`,
			want: `text/html; charset="iso-8859-1"`,
		},
		"no tag": {
			has:  `text/html; charset="iso-8859-1"`,
			want: `text/html; charset="iso-8859-1"`,
		},
		"no tag to params": {
			has:  `text/html"`,
			want: `text/html"`,
		},
		"multiple tags": {
			has:  `text/html; charset="iso-8859-1"<tag1> <tag2>`,
			want: `text/html; charset="iso-8859-1"`,
		},
		"nested tags": {
			has:  `text/html; charset="iso-8859-1"<tag1 blah-blah-blah <tag2>>`,
			want: `text/html; charset="iso-8859-1"`,
		},
		"with spaces": {
			has:  `text/html; charset="iso-8859-1"  <tag1>`,
			want: `text/html; charset="iso-8859-1"  `,
		},
		"multiple, nested and with spaces": {
			has:  `text/html; charset="iso-8859-1"  <tag1<tag2>> <tag3>`,
			want: `text/html; charset="iso-8859-1"  `,
		},
		"no params single tag": {
			has:  `text/html<tag "some text">`,
			want: `text/html`,
		},
		"unclosed tag": {
			has:  `text/html <unclosed tag`,
			want: `text/html <unclosed tag`,
		},
		"unopened tag": {
			has:  `text/html unopened tag>`,
			want: `text/html unopened tag>`,
		},
		"broken tag": {
			has:  `text/html >text<`,
			want: `text/html >text<`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := removeTrailingHTMLTags(tt.has)
			if got != tt.want {
				t.Errorf("should remove trainling HTML tags, has: %q, want: %q, got: %q", tt.has, tt.want, got)
			}
		})
	}
}

// TestAssembleRFC2231Params exercises the RFC 2231 continuation-parameter assembly added for
// https://github.com/jhillyerd/enmime/issues/109. Each case runs end-to-end through Parse so
// that failure modes (dropped params, leftover segments, garbage concatenation) are caught.
func TestAssembleRFC2231Params(t *testing.T) {
	testCases := []struct {
		label  string
		input  string
		mtype  string
		params map[string]string
	}{
		{
			label:  "multi-segment utf-8 happy path",
			input:  `attachment; filename*0*=utf-8''%E2%82%AC%20; filename*1*=%EB%AC%B8%EC%84%9C.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "€ 문서.txt"},
		},
		{
			label:  "multi-segment euc-kr happy path",
			input:  `attachment; filename*0*=euc-kr''%C0%CC; filename*1*=%2E%74%78%74`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "single-segment with charset decodes as percent-encoded",
			input:  `attachment; filename*=euc-kr''%C0%CC.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "single-segment ascii charset handled by stdlib",
			input:  `attachment; filename*=us-ascii''report-1.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "report-1.txt"},
		},
		{
			label:  "repeated charset prefix on every segment (Outlook)",
			input:  `attachment; filename*0*=euc-kr''%C6%C4; filename*1*=euc-kr''%C0%CF`,
			mtype:  "attachment",
			params: map[string]string{"filename": "파일"},
		},
		{
			label:  "segment gap assembles present segments only",
			input:  `attachment; filename*0*=euc-kr''%C0%CC; filename*2*=%2E%74%78%74`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "out-of-order segments assembled by index",
			input:  `attachment; filename*1*=%2E%74%78%74; filename*0*=euc-kr''%C0%CC`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "empty charset prefix segment",
			input:  `attachment; filename*0*=euc-kr''%C0%CC; filename*1*=''`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이"},
		},
		{
			label:  "unknown charset preserves value instead of dropping it",
			input:  `attachment; filename*0*=bogus-charset''%C0%CC; filename*1*=%2E%74%78%74`,
			mtype:  "attachment",
			params: map[string]string{"filename": "%C0%CC%2E%74%78%74"},
		},
		{
			label:  "malformed percent-encoding preserves raw value",
			input:  `attachment; filename*0*=euc-kr''%ZZ%41; filename*1*=%42`,
			mtype:  "attachment",
			params: map[string]string{"filename": "%ZZ%41%42"},
		},
		{
			label:  "apostrophe pair in plain segments survives literal",
			input:  `attachment; filename*0=don''t; filename*1=panic.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "don''tpanic.txt"},
		},
		{
			label:  "charset prefix stripped only from extended segment",
			input:  `attachment; filename*0*=utf-8''doc; filename*1=don''t.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "docdon''t.txt"},
		},
		{
			label:  "empty params ignored",
			input:  `attachment;;`,
			mtype:  "attachment",
			params: map[string]string{},
		},
		{
			label:  "no params untouched",
			input:  `text/plain`,
			mtype:  "text/plain",
			params: map[string]string{},
		},
		{
			label:  "plain filename param untouched",
			input:  `attachment; filename="x.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "x.txt"},
		},
		{
			label:  "single utf-8 extended param handled by stdlib",
			input:  `attachment; filename*=utf-8''%E2%82%AC%20a.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "€ a.txt"},
		},
		{
			label:  "charset with language tag in extended prefix",
			input:  `attachment; filename*0*=euc-kr'ko'%C0%CC; filename*1*=%2E%74%78%74`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "charset with language tag, single segment",
			input:  `attachment; filename*=us-ascii'en-us'Hello.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "Hello.txt"},
		},
		{
			label:  "quoted plain continuation segments are joined",
			input:  `test/plain; URL*0="ftp://"; URL*1="cs.utk.edu/pub"`,
			mtype:  "test/plain",
			params: map[string]string{"url": "ftp://cs.utk.edu/pub"},
		},
		{
			label:  "plain continuation segments with whitespace trimmed",
			input:  `attachment; filename*0= "long "; filename*1= name.txt `,
			mtype:  "attachment",
			params: map[string]string{"filename": "long name.txt"},
		},
		{
			label:  "double digit segment numbers, out of order",
			input:  `attachment; filename*10*=-name.txt; filename*0*=utf-8''long-; filename*1*=file`,
			mtype:  "attachment",
			params: map[string]string{"filename": "long-file-name.txt"},
		},
		{
			label:  "plain filename fallback superseded by continuations",
			input:  `attachment; filename="fallback.txt"; filename*0*=utf-8''long-; filename*1*=file.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "long-file.txt"},
		},
		{
			label:  "percent escape triplet split across encoded segment boundary",
			input:  `attachment; filename*0*=utf-8''data%2; filename*1*=4.csv`,
			mtype:  "attachment",
			params: map[string]string{"filename": "data$.csv"},
		},
		{
			label:  "multi-byte UTF-8 escape split across segment boundary",
			input:  `attachment; filename*0*=utf-8''ca%C; filename*1*=3%A9.pdf`,
			mtype:  "attachment",
			params: map[string]string{"filename": "caé.pdf"},
		},
		{
			label:  "encoded run flushes before plain segment",
			input:  `attachment; filename*0*=utf-8''caf%C3; filename*1*=%A9x; filename*2=.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "caféx.txt"},
		},
		{
			label:  "single-segment utf8 alias without hyphen",
			input:  `attachment; filename*=utf8''%E6%96%87%E6%A1%A3.pdf`,
			mtype:  "attachment",
			params: map[string]string{"filename": "文档.pdf"},
		},
		{
			label:  "single-segment ascii alias",
			input:  `attachment; filename*=ascii''report%201.pdf`,
			mtype:  "attachment",
			params: map[string]string{"filename": "report 1.pdf"},
		},
		{
			label:  "single-segment numbered utf8 alias with fallback",
			input:  `attachment; filename="fallback.pdf"; filename*0*=utf8''%E6%96%87%E6%A1%A3.pdf`,
			mtype:  "attachment",
			params: map[string]string{"filename": "文档.pdf"},
		},
		{
			label:  "single-segment utf-8 with leading space after equals",
			input:  `attachment; filename*= utf-8''%E2%82%AC%20a.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "€ a.txt"},
		},
		{
			label:  "single-segment utf-8 with trailing whitespace",
			input:  `attachment; filename*=utf-8''%E2%82%AC%20a.txt `,
			mtype:  "attachment",
			params: map[string]string{"filename": "€ a.txt"},
		},
		{
			label:  "single-segment non-utf-8 with space after equals",
			input:  `attachment; filename*= euc-kr''%C0%CC.txt`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "multi-segment encoded values with surrounding whitespace",
			input:  `attachment; filename*0*= utf-8''caf%C3 ; filename*1*= %A9.txt `,
			mtype:  "attachment",
			params: map[string]string{"filename": "café.txt"},
		},
		{
			label:  "quoted single-segment utf-8 extended param",
			input:  `attachment; filename*="utf-8''%E2%82%AC%20a.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "€ a.txt"},
		},
		{
			label:  "quoted single-segment utf-8 with semicolon and surrounding space",
			input:  `attachment; filename*= "utf-8''caf%C3%A9;1.txt" `,
			mtype:  "attachment",
			params: map[string]string{"filename": "café;1.txt"},
		},
		{
			label:  "quoted single-segment utf8 alias",
			input:  `attachment; filename*="utf8''%E6%96%87%E6%A1%A3.pdf"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "文档.pdf"},
		},
		{
			label:  "quoted single-segment non-utf-8 extended param",
			input:  `attachment; filename*="euc-kr''%C0%CC.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "quoted multi-segment encoded values",
			input:  `attachment; filename*0*="euc-kr''%C0%CC"; filename*1*="%2E%74%78%74"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "이.txt"},
		},
		{
			label:  "quoted plain continuation preserves Windows-style backslash sequences",
			input:  `attachment; filename*0="C:\temp"; filename*1="\file.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": `C:\temp\file.txt`},
		},
		{
			label:  "single plain segment with raw UTF-8 and leading space",
			input:  `attachment; filename*0= café.pdf`,
			mtype:  "attachment",
			params: map[string]string{"filename": "café.pdf"},
		},
		{
			label:  "plain continuation segments with raw UTF-8",
			input:  `attachment; filename*0="caf"; filename*1="é.txt"`,
			mtype:  "attachment",
			params: map[string]string{"filename": "café.txt"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.label, func(t *testing.T) {
			mtype, params, _, err := Parse(tc.input)
			if err != nil {
				t.Fatalf("got err %v, want nil", err)
			}
			if mtype != tc.mtype {
				t.Errorf("mtype got %q, want %q", mtype, tc.mtype)
			}
			for k, v := range tc.params {
				if params[k] != v {
					t.Errorf("params[%q] got %q, want %q", k, params[k], v)
				}
				delete(params, k)
			}
			for pname := range params {
				t.Errorf("Found unexpected param: %q=%q", pname, params[pname])
			}
		})
	}
}

func TestAssembleRFC2231ParamsString(t *testing.T) {
	// String-level checks of assembleRFC2231Params before it reaches the standard library.
	if got := assembleRFC2231Params("text/plain"); got != "text/plain" {
		t.Errorf("no-param input got %q, want unchanged", got)
	}
	if got := assembleRFC2231Params(`attachment; filename="x.txt"`); got != `attachment; filename="x.txt"` {
		t.Errorf("plain param got %q, want unchanged", got)
	}
	if got := assembleRFC2231Params(""); got != "" {
		t.Errorf("empty input got %q, want empty", got)
	}

	in := `attachment; filename*0*=euc-kr''%C6%C4; filename*1*=euc-kr''%C0%CF`
	out := assembleRFC2231Params(in)
	if strings.Count(out, "filename*") != 1 {
		t.Errorf("assembled string should collapse to one extended param, got %q", out)
	}
	if !strings.Contains(out, "utf-8''") {
		t.Errorf("assembled string should re-encode as utf-8 extended form, got %q", out)
	}

	// Failure paths must degrade to a recoverable quoted param, not an empty result.
	for _, in := range []string{
		`attachment; filename*0*=bogus-charset''%C0%CC; filename*1*=%2E%74%78%74`,
		`attachment; filename*0*=euc-kr''%ZZ%41; filename*1*=%42`,
	} {
		out := assembleRFC2231Params(in)
		mtype, params, _, err := Parse(out)
		if err != nil || mtype != "attachment" {
			t.Errorf("failure-path input %q did not survive re-parse: %q (%v)", in, out, err)
			continue
		}
		if params["filename"] == "" {
			t.Errorf("failure-path input %q silently dropped filename: %q", in, out)
		}
	}
}
