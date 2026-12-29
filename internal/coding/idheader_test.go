package coding_test

import (
	"testing"

	"github.com/jhillyerd/enmime/v2/internal/coding"
)

func TestFromIDHeader(t *testing.T) {
	testCases := []struct {
		input, want string
	}{
		{"", ""},
		{"<>", ""},
		{"<%🤯>", "%🤯"},
		{"<foo@inbucket.org>", "foo@inbucket.org"},
		{"<foo%25bar>", "foo%bar"},
		{"<foo%20bar>", "foo bar"},
		{"<foo+bar@inbucket.org>", "foo+bar@inbucket.org"},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got := coding.FromIDHeader(tc.input)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestToIDHeader(t *testing.T) {
	testCases := []struct {
		input, want string
	}{
		{"", "<>"},
		{"foo@inbucket.org", "<foo@inbucket.org>"},
		{"foo%bar", "<foo%25bar>"},
		{"foo bar", "<foo%20bar>"},
		{"img+1@example.com", "<img+1@example.com>"},
		{"1__=0ABB$09/C8@de.example.com", "<1__=0ABB$09/C8@de.example.com>"},
		{"a<b>\r\nc", "<a%3Cb%3E%0D%0Ac>"},
		{"é", "<%C3%A9>"},
	}
	for _, tc := range testCases {
		t.Run(tc.input, func(t *testing.T) {
			got := coding.ToIDHeader(tc.input)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
