package enmime_test

import (
	"strings"
	"testing"

	"github.com/jhillyerd/enmime/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOrderedHeaderKeys(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "parse order, not sorted",
			raw:  "Subject: hi\r\nFrom: a@example.com\r\nTo: b@example.com\r\nDate: Mon, 02 Jan 2006 15:04:05 -0700\r\n\r\nbody",
			want: []string{"Subject", "From", "To", "Date"},
		},
		{
			name: "repeated headers listed once at first position",
			raw: "Received: one\r\nFrom: a@example.com\r\nReceived: two\r\n" +
				"Subject: hi\r\nReceived: three\r\n\r\nbody",
			want: []string{"Received", "From", "Subject"},
		},
		{
			name: "folded header",
			raw:  "Subject: a very\r\n long subject\r\nFrom: a@example.com\r\nX-Last: z\r\n\r\nbody",
			want: []string{"Subject", "From", "X-Last"},
		},
		{
			name: "keys are canonicalized, case variants are one key",
			raw:  "subject: hi\r\nFROM: a@example.com\r\nSUBJECT: again\r\nx-mailer: m\r\n\r\nbody",
			want: []string{"Subject", "From", "X-Mailer"},
		},
		{
			name: "no headers",
			raw:  "\r\nbody",
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := enmime.ReadParts(strings.NewReader(tt.raw))
			require.NoError(t, err)
			assert.Equal(t, tt.want, p.OrderedHeaderKeys())

			e, err := enmime.ReadEnvelope(strings.NewReader(tt.raw))
			require.NoError(t, err)
			assert.Equal(t, tt.want, e.GetOrderedHeaderKeys())
			assert.ElementsMatch(t, e.GetHeaderKeys(), e.GetOrderedHeaderKeys())
		})
	}
}

func TestOrderedHeaderKeysMultipartChildren(t *testing.T) {
	raw := "Subject: hi\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=bb\r\n\r\n" +
		"--bb\r\nContent-Type: text/plain\r\nContent-Disposition: inline\r\nContent-Id: <x>\r\n\r\nhello\r\n" +
		"--bb--\r\n"
	p, err := enmime.ReadParts(strings.NewReader(raw))
	require.NoError(t, err)

	assert.Equal(t, []string{"Subject", "Mime-Version", "Content-Type"}, p.OrderedHeaderKeys())
	assert.Equal(t,
		[]string{"Content-Type", "Content-Disposition", "Content-Id"},
		p.FirstChild.OrderedHeaderKeys())

	// Clone keeps the order.
	assert.Equal(t, p.OrderedHeaderKeys(), p.Clone(nil).OrderedHeaderKeys())
}

func TestOrderedHeaderKeysAfterModification(t *testing.T) {
	raw := "Subject: hi\r\nFrom: a@example.com\r\nTo: b@example.com\r\n\r\nbody"
	e, err := enmime.ReadEnvelope(strings.NewReader(raw))
	require.NoError(t, err)

	// New keys follow the parsed ones, sorted; deleted keys disappear; replacing keeps position.
	require.NoError(t, e.AddHeader("X-Zebra", "z"))
	require.NoError(t, e.AddHeader("X-Alpha", "a"))
	require.NoError(t, e.DeleteHeader("From"))
	require.NoError(t, e.SetHeader("Subject", []string{"changed"}))

	want := []string{"Subject", "To", "X-Alpha", "X-Zebra"}
	assert.Equal(t, want, e.GetOrderedHeaderKeys())
	assert.Equal(t, want, e.Root.OrderedHeaderKeys())

	// Deleting a key and adding it back must not list it twice.
	require.NoError(t, e.DeleteHeader("To"))
	require.NoError(t, e.AddHeader("To", "c@example.com"))
	assert.Equal(t, []string{"Subject", "To", "X-Alpha", "X-Zebra"}, e.GetOrderedHeaderKeys())
}

func TestOrderedHeaderKeysNotParsed(t *testing.T) {
	assert.Nil(t, (&enmime.Envelope{}).GetOrderedHeaderKeys())
	assert.Nil(t, enmime.NewPart("text/plain").OrderedHeaderKeys())

	// No parse order recorded: all keys sorted, matching how Encode writes them.
	p := enmime.NewPart("text/plain")
	p.Header.Set("X-B", "1")
	p.Header.Set("X-A", "2")
	assert.Equal(t, []string{"X-A", "X-B"}, p.OrderedHeaderKeys())
}

func TestOrderedHeaderKeysEnvelopeClone(t *testing.T) {
	raw := "Subject: hi\r\nFrom: a@example.com\r\nTo: b@example.com\r\n\r\nbody"
	e, err := enmime.ReadEnvelope(strings.NewReader(raw))
	require.NoError(t, err)

	want := []string{"Subject", "From", "To"}
	clone := e.Clone()
	assert.Equal(t, want, clone.GetOrderedHeaderKeys())
	assert.Equal(t, want, clone.Root.OrderedHeaderKeys())

	require.NoError(t, clone.AddHeader("X-Clone", "c"))
	assert.Equal(t, []string{"Subject", "From", "To", "X-Clone"}, clone.GetOrderedHeaderKeys())
}

func TestOrderedHeaderKeysEnvelopeCloneWithoutRoot(t *testing.T) {
	assert.Nil(t, (&enmime.Envelope{}).Clone().GetOrderedHeaderKeys())
}

func TestOrderedHeaderKeysDirectMapWrite(t *testing.T) {
	p := enmime.NewPart("text/plain")
	p.Header["x-foo"] = []string{"1"}
	p.Header.Set("X-Bar", "2")

	assert.Equal(t, []string{"X-Bar", "x-foo"}, p.OrderedHeaderKeys())
}
