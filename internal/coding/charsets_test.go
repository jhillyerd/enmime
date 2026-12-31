package coding_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/jhillyerd/enmime/v2/internal/coding"
)

// Test an invalid character set with the CharsetReader
func TestInvalidCharsetReader(t *testing.T) {
	inputReader := strings.NewReader("unused")
	outputReader, err := coding.NewCharsetReader("INVALIDcharsetZZZ", inputReader)
	if outputReader != nil {
		t.Error("outputReader should be nil")
	}
	if err == nil {
		t.Error("err should not be nil")
	}
}

// Test some different character sets with the CharsetReader
func TestCharsetReader(t *testing.T) {
	var testTable = []struct {
		charset string
		input   []byte
		want    string
	}{
		{"utf-8", []byte("abcABC\u2014"), "abcABC\u2014"},
		{"windows-1250", []byte{'a', 'Z', 0x96}, "aZ\u2013"},
		{"big5", []byte{0xa1, 0x5d, 0xa1, 0x61, 0xa1, 0x71}, "\uff08\uff5b\u3008"},
		// utf-16 reads its byte order from a BOM and drops the BOM; without one it stays little-endian
		{"utf-16", []byte{0xfe, 0xff, 0x00, 'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9}, "Caf\u00e9"},
		{"utf-16", []byte{0xff, 0xfe, 'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9, 0x00}, "Caf\u00e9"},
		{"utf-16", []byte{'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9, 0x00}, "Caf\u00e9"},
		{"utf-7", []byte("Hello, World+ACE- 1 +- 1 +AD0- 2"), "Hello, World! 1 + 1 = 2"},
		// Two-byte characters and the single byte euro sign of code page 936
		{"gb2312", []byte{0xc4, 0xe3, 0xba, 0xc3, 0x80}, "\u4f60\u597d\u20ac"},
		{"gb18030", []byte{0x83, 0x30, 0xfe, 0x30}, "\ubc95"},
	}

	for _, tt := range testTable {
		inputReader := bytes.NewReader(tt.input)
		outputReader, err := coding.NewCharsetReader(tt.charset, inputReader)
		if err != nil {
			t.Error("err should be nil, got:", err)
		}
		result, err := io.ReadAll(outputReader)
		if err != nil {
			t.Error("err should be nil, got:", err)
		}
		got := string(result)
		if got != tt.want {
			t.Errorf("NewCharsetReader(%q, %q) = %q, want: %q", tt.charset, tt.input, got, tt.want)
		}
	}
}

// GB18030 four-byte sequences must decode under every label that maps to GBK
func TestCharsetReaderGBKFourByte(t *testing.T) {
	labels := []string{
		"chinese", "cp936", "csgb2312", "csiso58gb231280", "gb2312", "gb_2312", "gb_2312-80", "gbk",
		"iso-ir-58", "x-gbk",
	}
	input := []byte{0x83, 0x30, 0xfe, 0x30}
	want := "\ubc95"

	for _, label := range labels {
		t.Run(label, func(t *testing.T) {
			r, err := coding.NewCharsetReader(label, bytes.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("NewCharsetReader(%q, %q) = %q, want: %q", label, input, got, want)
			}
		})
	}
}

// Search for character set info inside of HTML
func TestFindCharsetInHTML(t *testing.T) {
	var ttable = []struct {
		input, want string
	}{
		{`<meta charset="UTF-8">`, "UTF-8"},
		{`<meta attrib="value" charset="us-ascii"/>`, "us-ascii"},
		{`<meta charset=big5 other=value>`, "big5"},
		{`<meta charset=us-ascii>`, "us-ascii"},
		{`<meta charset=windows-1250/>`, "windows-1250"},
		{`<meta>`, ""},
	}

	for _, tt := range ttable {
		got := coding.FindCharsetInHTML(tt.input)
		if got != tt.want {
			t.Errorf("Got: %q, want: %q, for: %q", got, tt.want, tt.input)
		}
	}
}

func TestConvertToUTF8String(t *testing.T) {
	var testTable = []struct {
		charset string
		input   []byte
		want    string
	}{
		{"utf-8", []byte("abcABC\u2014"), "abcABC\u2014"},
		{"windows-1250", []byte{'a', 'Z', 0x96}, "aZ\u2013"},
		{"big5", []byte{0xa1, 0x5d, 0xa1, 0x61, 0xa1, 0x71}, "\uff08\uff5b\u3008"},
		// utf-16 reads its byte order from a BOM and drops the BOM; without one it stays little-endian
		{"utf-16", []byte{0xfe, 0xff, 0x00, 'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9}, "Caf\u00e9"},
		{"utf-16", []byte{0xff, 0xfe, 'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9, 0x00}, "Caf\u00e9"},
		{"utf-16", []byte{'C', 0x00, 'a', 0x00, 'f', 0x00, 0xe9, 0x00}, "Caf\u00e9"},
	}
	// Success Conditions
	for _, v := range testTable {
		s, err := coding.ConvertToUTF8String(v.charset, v.input)
		if err != nil {
			t.Error("UTF-8 conversion failed")
		}
		if s != v.want {
			t.Errorf("Got %s, but wanted %s", s, v.want)
		}
	}
	// Fail for unsupported charset
	_, err := coding.ConvertToUTF8String("123", []byte("there is no 123 charset"))
	if err == nil {
		t.Error("Charset 123 should not exist")
	}
}
