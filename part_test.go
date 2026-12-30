package enmime_test

import (
	"encoding/base64"
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jhillyerd/enmime/v2"
	"github.com/jhillyerd/enmime/v2/internal/test"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlainTextPart(t *testing.T) {
	var want, got string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "textplain.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	want = "7bit"
	got = p.Header.Get("Content-Transfer-Encoding")
	if got != want {
		t.Errorf("Content-Transfer-Encoding got: %q, want: %q", got, want)
	}

	want = "Test of text/plain section"
	test.ContentContainsString(t, p.Content, want)
}

func TestQuotedPrintablePartPreservesByteAfterWrap(t *testing.T) {
	input := strings.Repeat("short line\n", 279) + strings.Repeat("a", 1024) + "END"
	message := "Content-Type: application/octet-stream\r\n" +
		"Content-Disposition: attachment; filename=\"long-line.txt\"\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n" + input
	p, err := enmime.ReadParts(strings.NewReader(message))
	require.NoError(t, err)
	require.NotNil(t, p)
	assert.Empty(t, p.Errors)
	assert.Equal(t, "long-line.txt", p.FileName)
	if got := string(p.Content); got != input {
		t.Errorf("attachment content differs: got %d bytes, want %d", len(got), len(input))
	}
}

func TestContentTypeSuffixParamNotDropped(t *testing.T) {
	// "name" carries the attachment filename and must not be dropped just
	// because "name=" is a substring of the earlier "xname=" param (#162).
	r := strings.NewReader("Content-Type: application/octet-stream; xname=\"detail\"; name=\"report.pdf\"\r\n" +
		"\r\nbody\r\n")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}
	if got, want := p.FileName, "report.pdf"; got != want {
		t.Errorf("FileName got %q, want %q", got, want)
	}
}

func TestAddChildInfiniteLoops(_ *testing.T) {
	// Part adds itself
	parentPart := &enmime.Part{
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "0",
	}
	parentPart.AddChild(parentPart)

	// Part adds its own FirstChild
	childPart := &enmime.Part{
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	parentPart.FirstChild = childPart
	parentPart.AddChild(childPart)

	parentPart.FirstChild = nil
	// Part adds a child that is its own NextSibling
	childPart.NextSibling = childPart
	parentPart.AddChild(childPart)
}

func TestDeleteChild(t *testing.T) {
	newTree := func() (parent, a, b, c *enmime.Part) {
		parent = &enmime.Part{PartID: "0"}
		a = &enmime.Part{PartID: "1"}
		b = &enmime.Part{PartID: "2"}
		c = &enmime.Part{PartID: "3"}
		parent.AddChild(a)
		parent.AddChild(b)
		parent.AddChild(c)
		return
	}

	childIDs := func(parent *enmime.Part) string {
		var ids []string
		for p := parent.FirstChild; p != nil; p = p.NextSibling {
			ids = append(ids, p.PartID)
		}
		return strings.Join(ids, ",")
	}

	t.Run("removes a middle child and relinks siblings", func(t *testing.T) {
		parent, _, b, _ := newTree()
		parent.DeleteChild(b)
		if got, want := childIDs(parent), "1,3"; got != want {
			t.Errorf("children got %q, want %q", got, want)
		}
		if b.Parent != nil || b.NextSibling != nil {
			t.Errorf("removed child should be detached, got Parent=%v NextSibling=%v", b.Parent, b.NextSibling)
		}
	})

	t.Run("removes the first child", func(t *testing.T) {
		parent, a, _, _ := newTree()
		parent.DeleteChild(a)
		if got, want := childIDs(parent), "2,3"; got != want {
			t.Errorf("children got %q, want %q", got, want)
		}
		if parent.FirstChild == nil || parent.FirstChild.PartID != "2" {
			t.Errorf("FirstChild not relinked, got %v", parent.FirstChild)
		}
		if a.Parent != nil || a.NextSibling != nil {
			t.Errorf("removed child should be detached")
		}
	})

	t.Run("removes the last child", func(t *testing.T) {
		parent, _, _, c := newTree()
		parent.DeleteChild(c)
		if got, want := childIDs(parent), "1,2"; got != want {
			t.Errorf("children got %q, want %q", got, want)
		}
	})

	t.Run("ignores a part that is not a child", func(t *testing.T) {
		parent, _, _, _ := newTree()
		parent.DeleteChild(&enmime.Part{PartID: "x"})
		if got, want := childIDs(parent), "1,2,3"; got != want {
			t.Errorf("children got %q, want %q", got, want)
		}
	})

	t.Run("nil child and nil receiver are safe", func(t *testing.T) {
		parent, _, _, _ := newTree()
		parent.DeleteChild(nil)
		if got, want := childIDs(parent), "1,2,3"; got != want {
			t.Errorf("children got %q, want %q", got, want)
		}
		var nilPart *enmime.Part
		nilPart.DeleteChild(parent)
	})
}

func TestQuotedPrintablePart(t *testing.T) {
	var want, got string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "quoted-printable.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	want = "quoted-printable"
	got = p.Header.Get("Content-Transfer-Encoding")
	if got != want {
		t.Errorf("Content-Transfer-Encoding got: %q, want: %q", got, want)
	}

	want = "Start=ABC=Finish"
	test.ContentEqualsString(t, p.Content, want)
}

func TestQuotedPrintableInvalidPart(t *testing.T) {
	var want, got string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "quoted-printable-invalid.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "text/plain",
		Charset:     "utf-8",
		Disposition: "inline",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	want = "quoted-printable"
	got = p.Header.Get("Content-Transfer-Encoding")
	if got != want {
		t.Errorf("Content-Transfer-Encoding got: %q, want: %q", got, want)
	}

	want = "Stuffs’s Weekly Summary"
	test.ContentContainsString(t, p.Content, want)
}

func TestMultiAlternParts(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "multialtern.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/alternative",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

// TestRootMissingContentType expects a default content type to be set for the root if not specified
func TestRootMissingContentType(t *testing.T) {
	var want string
	r := test.OpenTestData("parts", "missing-ctype-root.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}
	want = "text/plain"
	if p.ContentType != want {
		t.Errorf("Content-Type got: %q, want: %q", p.ContentType, want)
	}
	want = "us-ascii"
	if p.Charset != want {
		t.Errorf("Charset got: %q, want: %q", p.Charset, want)
	}
}

func TestPartMissingContentType(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "missing-ctype.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/alternative",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		// No ContentType
		PartID: "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

func TestPartEmptyHeader(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "empty-header.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/alternative",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild

	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		// No ContentType
		PartID: "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

func TestPartHeaders(t *testing.T) {
	r := test.OpenTestData("parts", "header-only.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatal(err)
	}

	want := "text/html"
	if p.ContentType != want {
		t.Errorf("ContentType %q, want %q", p.ContentType, want)
	}
	want = "file.html"
	if p.FileName != want {
		t.Errorf("FileName %q, want %q", p.FileName, want)
	}
	want = "utf-8"
	if p.Charset != want {
		t.Errorf("Charset %q, want %q", p.Charset, want)
	}
	want = "inline"
	if p.Disposition != want {
		t.Errorf("Disposition %q, want %q", p.Disposition, want)
	}
	want = "part123456@inbucket.org"
	if p.ContentID != want {
		t.Errorf("ContentID %q, want %q", p.ContentID, want)
	}
}

func TestMultiMixedParts(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "multimixed.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/mixed",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "Section one"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "Section two"
	test.ContentContainsString(t, p.Content, want)
}

func TestMultiSkipMalformedPart(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "multi-malformed.raw")
	parser := enmime.NewParser(enmime.SkipMalformedParts(true))
	p, err := parser.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/mixed",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "Section one"
	test.ContentContainsString(t, p.Content, want)

	// Verify sibling is Section two and not the malformed part.
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "3",
	}
	test.ComparePart(t, p, wantp)

	want = "Section two"
	test.ContentContainsString(t, p.Content, want)
}

func TestReadPartErrorPolicy(t *testing.T) {
	// example policy 1
	examplePolicy1 := enmime.AllowCorruptTextPartErrorPolicy

	// example policy 2: recover partial content from base64.CorruptInputError when content type is text/plain
	examplePolicy2 := enmime.ReadPartErrorPolicy(func(p *enmime.Part, err error) bool {
		if enmime.IsBase64CorruptInputError(err) && p.ContentType == "text/plain" {
			return true
		}
		return false
	})

	// example policy 3: always recover the partial content read, no matter the error
	examplePolicy3 := enmime.ReadPartErrorPolicy(func(_ *enmime.Part, _ error) bool {
		return true
	})

	plainContent := "Hello World!"
	htmlContent := "<p>Hello World</p>"

	illegalBase64Error := enmime.Error{
		Name:   enmime.ErrorMalformedBase64,
		Detail: "illegal base64 data at input byte 0",
		Severe: true,
	}

	keepingBufferWarning := enmime.Error{
		Name:   enmime.ErrorMalformedChildPart,
		Detail: "partial content: illegal base64 data at input byte 0",
		Severe: false,
	}

	tests := map[string]struct {
		policy                       enmime.ReadPartErrorPolicy
		expectedPlainTextPartContent string
		expectedHTMLPartContent      string
		expectedErrorPlainTextPart   enmime.Error
		expectedErrorHTMLPart        enmime.Error
	}{
		"no policy (default behavior)": {
			policy:                       nil,
			expectedPlainTextPartContent: "",
			expectedErrorPlainTextPart:   illegalBase64Error,
			expectedHTMLPartContent:      "",
			expectedErrorHTMLPart:        illegalBase64Error,
		},
		"keep buffer according to policy 1": {
			policy:                       examplePolicy1,
			expectedPlainTextPartContent: plainContent,
			expectedErrorPlainTextPart:   keepingBufferWarning,
			expectedHTMLPartContent:      htmlContent,
			expectedErrorHTMLPart:        keepingBufferWarning,
		},
		"keep buffer according to policy 2": {
			policy:                       examplePolicy2,
			expectedPlainTextPartContent: plainContent,
			expectedErrorPlainTextPart:   keepingBufferWarning,
			expectedHTMLPartContent:      "",
			expectedErrorHTMLPart:        illegalBase64Error,
		},
		"keep buffer according to policy 3": {
			policy:                       examplePolicy3,
			expectedPlainTextPartContent: plainContent,
			expectedErrorPlainTextPart:   keepingBufferWarning,
			expectedHTMLPartContent:      htmlContent,
			expectedErrorHTMLPart:        keepingBufferWarning,
		},
	}

	for testName, testData := range tests {
		t.Run(testName, func(t *testing.T) {
			r := test.OpenTestData("parts", "extra-base64-character.raw")
			parser := enmime.NewParser(enmime.SetReadPartErrorPolicy(testData.policy))
			p, err := parser.ReadParts(r)

			if err != nil {
				t.Fatalf("Unexpected parse error: %+v", err)
			}

			var expectedPart *enmime.Part

			// Examine root
			expectedPart = &enmime.Part{
				FirstChild:  test.PartExists,
				ContentType: "multipart/alternative",
				PartID:      "0",
			}
			expectedSubject := "Each part contains 1 extra base64 character (4*n + 1)"
			gotSubject := p.Header.Get("Subject")

			test.ComparePart(t, p, expectedPart)
			test.ContentEqualsString(t, p.Content, "")
			if gotSubject != expectedSubject {
				t.Errorf("Subject got: %q, expected: %q", gotSubject, expectedSubject)
			}

			// Examine parts
			expectedCharset := "utf-8"
			expectedContentTransferEncoding := "base64"
			var foundExpectedErr bool

			// Examine first child
			p = p.FirstChild
			expectedPart = &enmime.Part{
				Parent:      test.PartExists,
				NextSibling: test.PartExists,
				ContentType: "text/plain",
				Charset:     expectedCharset,
				PartID:      "1",
			}
			gotContentTransferEncoding := p.Header.Get("Content-Transfer-Encoding")

			test.ComparePart(t, p, expectedPart)
			test.ContentEqualsString(t, p.Content, testData.expectedPlainTextPartContent)
			if gotContentTransferEncoding != expectedContentTransferEncoding {
				t.Errorf("Content-Transfer-Encoding got: %q, expected: %q", gotContentTransferEncoding, expectedContentTransferEncoding)
			}
			foundExpectedErr = false
			for _, v := range p.Errors {
				if *v == testData.expectedErrorPlainTextPart {
					foundExpectedErr = true
					break
				}
			}
			if !foundExpectedErr {
				t.Errorf("Expected to find error: %v", testData.expectedErrorPlainTextPart)
			}

			// Examine second child
			p = p.NextSibling
			expectedPart = &enmime.Part{
				Parent:      test.PartExists,
				ContentType: "text/html",
				Charset:     expectedCharset,
				PartID:      "2",
			}
			gotContentTransferEncoding = p.Header.Get("Content-Transfer-Encoding")

			test.ComparePart(t, p, expectedPart)
			test.ContentEqualsString(t, p.Content, testData.expectedHTMLPartContent)
			if gotContentTransferEncoding != expectedContentTransferEncoding {
				t.Errorf("Content-Transfer-Encoding got: %q, expected: %q", gotContentTransferEncoding, expectedContentTransferEncoding)
			}
			foundExpectedErr = false
			for _, v := range p.Errors {
				if *v == testData.expectedErrorHTMLPart {
					foundExpectedErr = true
					break
				}
			}
			if !foundExpectedErr {
				t.Errorf("Expected to find error: %v", testData.expectedErrorHTMLPart)
			}
		})
	}
}

// TestReadPartErrorPolicyBase64Cleaner covers a different error path than
// TestReadPartErrorPolicy above: errors collected by the internal
// Base64Cleaner (invalid, non-alphabet bytes silently stripped from a base64
// stream rather than surfaced as a decode error) must also be offered to the
// configured ReadPartErrorPolicy, not unconditionally downgraded to
// warnings. testdata/low-quality/malformed-base64-attach.raw's
// application/msword attachment decodes successfully after cleaning
// (`PGh0*bWw+Cg==` has a single stray `*`), so it never reaches
// base64.CorruptInputError and previously bypassed the policy entirely.
func TestReadPartErrorPolicyBase64Cleaner(t *testing.T) {
	var policyCalled bool
	rejectPolicy := enmime.ReadPartErrorPolicy(func(_ *enmime.Part, _ error) bool {
		policyCalled = true
		return false
	})

	r := test.OpenTestData("low-quality", "malformed-base64-attach.raw")
	parser := enmime.NewParser(enmime.SetReadPartErrorPolicy(rejectPolicy))
	_, err := parser.ReadParts(r)

	if !policyCalled {
		t.Error("ReadPartErrorPolicy was not called for a Base64Cleaner-collected error")
	}
	if err == nil {
		t.Error("Expected ReadParts to fail since the policy returned false")
	}
}

func TestMultiNoSkipMalformedPartFails(t *testing.T) {
	r := test.OpenTestData("parts", "multi-malformed.raw")
	parser := enmime.NewParser(enmime.SkipMalformedParts(false))
	_, err := parser.ReadParts(r)
	if err == nil {
		t.Fatal("Expecting parsing to fail")
	}

	if !strings.Contains(err.Error(), "malformed MIME header initial line") {
		t.Fatal("Expecting for error to contain \"malformed MIME header\" error")
	}
}

func TestMultiOtherParts(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "multiother.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/x-enmime",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "Section one"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "Section two"
	test.ContentContainsString(t, p.Content, want)
}

func TestNestedAlternParts(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "nestedmulti.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "multipart/alternative",
		FirstChild:  test.PartExists,
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		FirstChild:  test.PartExists,
		ContentType: "multipart/related",
		PartID:      "2.0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// First nested
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2.1",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)

	// Second nested
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Disposition: "inline",
		FileName:    "attach.txt",
		PartID:      "2.2",
	}
	test.ComparePart(t, p, wantp)

	want = "An inline text attachment"
	test.ContentContainsString(t, p.Content, want)

	// Third nested
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/plain",
		Disposition: "inline",
		FileName:    "attach2.txt",
		PartID:      "2.3",
	}
	test.ComparePart(t, p, wantp)

	want = "Another inline text attachment"
	test.ContentContainsString(t, p.Content, want)
}

func TestPartSimilarBoundary(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "similar-boundary.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "multipart/mixed",
		FirstChild:  test.PartExists,
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "Section one"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		FirstChild:  test.PartExists,
		ContentType: "multipart/alternative",
		PartID:      "2.0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// First nested
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "2.1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Second nested
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2.2",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

// Check we don't UTF-8 decode attachments
func TestBinaryDecode(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "bin-attach.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/mixed",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "application/octet-stream",
		Charset:     "us-ascii",
		Disposition: "attachment",
		FileName:    "test.bin",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	wantBytes := []byte{
		0x50, 0x4B, 0x03, 0x04, 0x14, 0x00, 0x08, 0x00,
		0x08, 0x00, 0xC2, 0x02, 0x29, 0x4A, 0x00, 0x00}
	test.ContentEqualsBytes(t, p.Content, wantBytes)
}

func TestMultiBase64Parts(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "multibase64.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/mixed",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	test.ContentEqualsString(t, p.Content, "")

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "A text section"
	test.ContentContainsString(t, p.Content, want)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Disposition: "attachment",
		FileName:    "test.html",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "<html>"
	test.ContentContainsString(t, p.Content, want)
}

func TestBadBoundaryTerm(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "badboundary.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/alternative",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/plain",
		Charset:     "us-ascii",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	// Examine sibling
	p = p.NextSibling
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		NextSibling: test.PartExists,
		ContentType: "text/html",
		Charset:     "us-ascii",
		PartID:      "2",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

func TestClonePart(t *testing.T) {
	r := test.OpenTestData("parts", "multiother.raw")
	p, err := enmime.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	clone := p.Clone(nil)
	test.ComparePart(t, clone, p)
}

func TestClonePartIsIndependent(t *testing.T) {
	p := enmime.NewPart("text/calendar")
	p.ContentTypeParams["method"] = "REQUEST"
	p.FileModDate = time.Date(2020, 1, 2, 3, 4, 0, 0, time.UTC)
	p.OrigCharset = "iso-8859-1"
	p.Header.Set("X-Test", "original")

	clone := p.Clone(nil)
	assert.Equal(t, p.ContentTypeParams, clone.ContentTypeParams)
	assert.Equal(t, p.FileModDate, clone.FileModDate)
	assert.Equal(t, p.OrigCharset, clone.OrigCharset)

	clone.ContentTypeParams["method"] = "CANCEL"
	clone.Header.Set("X-Test", "changed")
	assert.Equal(t, "REQUEST", p.ContentTypeParams["method"])
	assert.Equal(t, "original", p.Header.Get("X-Test"))
}

func TestHtmlPartHasBoundary(t *testing.T) {
	var want string
	var wantp *enmime.Part
	r := test.OpenTestData("parts", "html-with-boundary.raw")
	p, err := enmime.ReadParts(r)

	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	// Examine root
	wantp = &enmime.Part{
		FirstChild:  test.PartExists,
		ContentType: "multipart/mixed",
		PartID:      "0",
	}
	test.ComparePart(t, p, wantp)

	// Examine first child
	p = p.FirstChild
	wantp = &enmime.Part{
		Parent:      test.PartExists,
		ContentType: "text/html",
		Charset:     "UTF-8",
		PartID:      "1",
	}
	test.ComparePart(t, p, wantp)

	want = "An HTML section"
	test.ContentContainsString(t, p.Content, want)
}

func TestBarrenContentType(t *testing.T) {
	r := test.OpenTestData("parts", "barren-content-type.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatal(err)
	}

	wantp := &enmime.Part{
		PartID:      "0",
		Disposition: "attachment",
	}
	test.ComparePart(t, p, wantp)

	expected := enmime.ErrorMissingContentType
	satisfied := false
	for _, perr := range p.Errors {
		if perr.Name == expected {
			satisfied = true
			if perr.Severe {
				t.Errorf("Expected Severe to be false, got true for %q", perr.Name)
			}
		}
	}
	if !satisfied {
		t.Errorf(
			"Did not find expected error on part. Expected %q, but had: %v",
			expected,
			p.Errors)
	}
}

func TestEmptyContentTypeBadContent(t *testing.T) {
	r := test.OpenTestData("parts", "empty-ctype-bad-content.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatal(err)
	}

	wantp := &enmime.Part{
		PartID:      "1",
		Parent:      test.PartExists,
		Disposition: "",
	}
	test.ComparePart(t, p.FirstChild, wantp)

	expected := enmime.ErrorMissingContentType
	satisfied := false
	for _, perr := range p.FirstChild.Errors {
		if perr.Name == expected {
			satisfied = true
			if perr.Severe {
				t.Errorf("Expected Severe to be false, got true for %q", perr.Name)
			}
		}
	}
	if !satisfied {
		t.Errorf(
			"Did not find expected error on part. Expected %q, but had: %v",
			expected,
			p.Errors)
	}
}

func TestMalformedContentTypeParams(t *testing.T) {
	r := test.OpenTestData("parts", "malformed-content-type-params.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("%+v", err)
	}
	wantp := &enmime.Part{
		PartID:      "0",
		ContentType: "text/html",
	}
	test.ComparePart(t, p, wantp)

	expected := enmime.ErrorMalformedHeader
	satisfied := false
	for _, perr := range p.Errors {
		if perr.Name == expected {
			satisfied = true
			if perr.Severe {
				t.Errorf("Expected Severe to be false, got true for %q", perr.Name)
			}
		}
	}
	if !satisfied {
		t.Errorf(
			"Did not find expected error on part. Expected %q, but had: %v",
			expected,
			p.Errors)
	}
}

func TestContentTypeParamUnquotedSpecial(t *testing.T) {
	r := test.OpenTestData("parts", "unquoted-ctype-param-special.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("%+v", err)
	}

	wantp := &enmime.Part{
		PartID:      "0",
		ContentType: "text/calendar",
		Disposition: "attachment",
		FileName:    "calendar.ics",
	}
	test.ComparePart(t, p, wantp)
}

func TestNoClosingBoundary(t *testing.T) {
	r := test.OpenTestData("parts", "multimixed-no-closing-boundary.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Errorf("%+v", err)
	}
	if p == nil {
		t.Fatal("Expected part but got nil")
	}

	wantp := &enmime.Part{
		Parent:      test.PartExists,
		PartID:      "1",
		ContentType: "text/html",
		Charset:     "UTF-8",
	}
	test.ComparePart(t, p.FirstChild, wantp)

	expected := "Missing Boundary"
	hasCorrectError := false
	for _, v := range p.Errors {
		if v.Severe {
			t.Errorf("Expected Severe to be false, got true for %q", v.Name)
		}
		if v.Name == expected {
			hasCorrectError = true
		}
	}
	if !hasCorrectError {
		t.Fatalf("Did not find expected error on part. Expected %q but got %v", expected, p.Errors)
	}
}

func TestContentTypeParamMissingClosingQuote(t *testing.T) {
	r := test.OpenTestData("parts", "missing-closing-param-quote.raw")
	p, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatalf("%+v", err)
	}

	wantp := &enmime.Part{
		PartID:      "0",
		ContentType: "text/html",
		Charset:     "UTF-8Return-Path: bounce-810_HTML-769869545-477063-1070564-43@bounce.email.oflce57578375.com",
	}
	test.ComparePart(t, p, wantp)

	expected := enmime.ErrorCharsetConversion
	satisfied := false
	for _, perr := range p.Errors {
		if perr.Name == expected {
			satisfied = true
			if perr.Severe {
				t.Errorf("Expected Severe to be false, got true for %q", perr.Name)
			}
		}
	}
	if !satisfied {
		t.Errorf(
			"Did not find expected error on part. Expected %q, but had: %v",
			expected,
			p.Errors)
	}
}

func TestChardetFailure(t *testing.T) {
	const expectedContent = "GIF89ad\x00\x04\x00\x80\x00\x00\x00f\xccf\xff\x99!\xf9\x04\x00\x00\x00\x00\x00,\x00\x00\x00\x00d\x00\x04\x00\x00\x02\x1a\x8c\x8f\xa9\xcb\xed\x0f\xa3\x9c\xb4\xda\xeb\x80\u07bc\xfb\x0f\x86\xe2H\x96扦\xea*\x16\x00;"

	t.Run("text part", func(t *testing.T) {
		r := test.OpenTestData("parts", "chardet-fail.raw")
		p, err := enmime.ReadParts(r)
		if err != nil {
			t.Fatal(err)
		}
		wantp := &enmime.Part{
			PartID:      "0",
			ContentType: "text/plain",
			ContentID:   "part3.E34FF3C4.059DAD00@example.com",
			FileName:    "rzkly.txt",
		}
		test.ComparePart(t, p, wantp)
		expected := enmime.ErrorCharsetDeclaration
		satisfied := false
		for _, perr := range p.Errors {
			if perr.Name == expected {
				satisfied = true
				if perr.Severe {
					t.Errorf("Expected Severe to be false, got true for %q", perr.Name)
				}
			}
		}
		if !satisfied {
			t.Errorf(
				"Did not find expected error on part. Expected %q, but had: %v",
				expected,
				p.Errors)
		}
		test.ContentEqualsString(t, p.Content, expectedContent)
	})

	t.Run("non-text part", func(t *testing.T) {
		r := test.OpenTestData("parts", "chardet-fail-non-txt.raw")
		p, err := enmime.ReadParts(r)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Errors) > 0 {
			t.Errorf("Errors encountered while processing part: %v", p.Errors)
		}
		wantp := &enmime.Part{
			PartID:      "0",
			ContentType: "image/gif",
			ContentID:   "part3.E34FF3C4.059DAD00@example.com",
			FileName:    "rzkly.gif",
		}
		test.ComparePart(t, p, wantp)
		test.ContentEqualsString(t, p.Content, expectedContent)
	})

	t.Run("not enough characters part", func(t *testing.T) {
		r := test.OpenTestData("parts", "chardet-fail-not-long-enough.raw")
		p, err := enmime.ReadParts(r)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Errors) > 0 {
			t.Errorf("Errors encountered while processing part: %v", p.Errors)
		}
		wantp := &enmime.Part{
			PartID:      "0",
			ContentType: "text/plain",
			Charset:     "UTF-8",
		}
		test.ComparePart(t, p, wantp)
		test.ContentEqualsString(t, p.Content, "和弟弟\r\n")
	})
}

func TestChardetSuccess(t *testing.T) {
	// Testdata in these tests licensed under CC0: Public Domain
	t.Run("big-5 data in us-ascii part", func(t *testing.T) {
		r := test.OpenTestData("parts", "chardet-success-big-5.raw")
		p, err := enmime.ReadParts(r)
		if err != nil {
			t.Fatal(err)
		}
		expectedErr := enmime.Error{
			Name:   "Character Set Declaration Mismatch",
			Detail: "declared charset \"us-ascii\", detected \"Big5\", confidence 100",
			Severe: false,
		}
		foundExpectedErr := false
		if len(p.Errors) > 0 {
			for _, v := range p.Errors {
				if *v == expectedErr {
					foundExpectedErr = true
				} else {
					t.Errorf("Error encountered while processing part: %v", v)
				}
			}
		}
		if !foundExpectedErr {
			t.Errorf("Expected to find %v warning", expectedErr)
		}
		wantp := &enmime.Part{
			PartID:      "0",
			ContentType: "text/plain",
			Charset:     "Big5",
		}
		test.ComparePart(t, p, wantp)
	})

	t.Run("iso-8859-1 data in us-ascii part", func(t *testing.T) {
		r := test.OpenTestData("parts", "chardet-success-iso-8859-1.raw")
		p, err := enmime.ReadParts(r)
		if err != nil {
			t.Fatal(err)
		}
		expectedErr := enmime.Error{
			Name:   "Character Set Declaration Mismatch",
			Detail: "declared charset \"us-ascii\", detected \"ISO-8859-1\", confidence 90",
			Severe: false,
		}
		foundExpectedErr := false
		if len(p.Errors) > 0 {
			for _, v := range p.Errors {
				if *v == expectedErr {
					foundExpectedErr = true
				} else {
					t.Errorf("Error encountered while processing part: %v", v)
				}
			}
		}
		if !foundExpectedErr {
			t.Errorf("Expected to find %v warning", expectedErr)
		}
		wantp := &enmime.Part{
			PartID:      "0",
			ContentType: "text/plain",
			Charset:     "ISO-8859-1",
		}
		test.ComparePart(t, p, wantp)
	})
}

func TestCtypeInvalidCharacters(t *testing.T) {
	r := test.OpenTestData("parts", "ctype-invalid-characters.raw")
	parser := enmime.NewParser(enmime.StripMediaTypeInvalidCharacters(true))
	p, err := parser.ReadParts(r)
	if err != nil {
		t.Fatal(err)
	}

	wantp := &enmime.Part{
		PartID:      "0",
		ContentType: "text/plain",
	}

	test.ComparePart(t, p, wantp)
}

func TestDisableCharacterDetectionPart(t *testing.T) {
	var wantp *enmime.Part

	// chardet considers this test file to be ISO-8859-1.
	r := test.OpenTestData("parts", "chardet-detection.raw")
	parser := enmime.NewParser(enmime.DisableCharacterDetection(true))
	p, err := parser.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "text/plain",
		PartID:      "0",
		Charset:     "utf-8",
	}

	test.ComparePart(t, p, wantp)
}

func TestCharacterDetectionRunes(t *testing.T) {
	var wantp *enmime.Part

	// chardet considers this test file to be ISO-8859-1.
	r := test.OpenTestData("parts", "chardet-detection.raw")

	// Set minimum higher than test file length.
	parser := enmime.NewParser(enmime.MinCharsetDetectRunes(150))
	p, err := parser.ReadParts(r)

	// Examine root
	if err != nil {
		t.Fatalf("Unexpected parse error: %+v", err)
	}
	if p == nil {
		t.Fatal("Root node should not be nil")
	}

	wantp = &enmime.Part{
		ContentType: "text/plain",
		PartID:      "0",
		Charset:     "utf-8",
	}

	test.ComparePart(t, p, wantp)
}

func TestCharacterDetectionAllocations(t *testing.T) {
	raw := "Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		strings.Repeat("The café on the corner serves crème brûlée.\r\n", 20000)
	allocated := func(parser *enmime.Parser) uint64 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := parser.ReadParts(strings.NewReader(raw))
		runtime.ReadMemStats(&after)
		require.NoError(t, err)
		return after.TotalAlloc - before.TotalAlloc
	}

	detected := allocated(enmime.NewParser())
	declared := allocated(enmime.NewParser(enmime.DisableCharacterDetection(true)))
	assert.Less(t, detected, declared+2*uint64(len(raw)))
}

// buildPartsMessage returns a MIME message containing n text/plain parts inside a single
// multipart/mixed container.
func buildPartsMessage(n int) string {
	var b strings.Builder
	b.WriteString("Content-Type: multipart/mixed; boundary=BOUND\r\n\r\n")
	for range n {
		b.WriteString("--BOUND\r\nContent-Type: text/plain\r\n\r\nbody\r\n")
	}
	b.WriteString("--BOUND--\r\n")
	return b.String()
}

// buildNestedPartsMessage returns a MIME message whose root container holds two text parts and
// one nested multipart container holding two more: five parts in total, excluding the root.
func buildNestedPartsMessage() string {
	return "Content-Type: multipart/mixed; boundary=BOUND\r\n" +
		"\r\n" +
		"--BOUND\r\nContent-Type: text/plain\r\n\r\nfirst\r\n" +
		"--BOUND\r\nContent-Type: multipart/mixed; boundary=NESTED\r\n\r\n" +
		"--NESTED\r\nContent-Type: text/plain\r\n\r\nnested one\r\n" +
		"--NESTED\r\nContent-Type: text/plain\r\n\r\nnested two\r\n" +
		"--NESTED--\r\n" +
		"--BOUND\r\nContent-Type: text/plain\r\n\r\nsecond\r\n" +
		"--BOUND--\r\n"
}

// countParts returns the number of parts in the tree rooted at root, excluding root itself.
// Multipart containers count as parts.
func countParts(root *enmime.Part) int {
	return len(root.BreadthMatchAll(func(_ *enmime.Part) bool { return true })) - 1
}

func TestMaxMIMEParts(t *testing.T) {
	t.Run("message under limit parses", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEParts(5))
		p, err := parser.ReadParts(strings.NewReader(buildPartsMessage(4)))
		require.NoError(t, err)
		assert.Equal(t, 4, countParts(p))
	})

	t.Run("message at limit parses", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEParts(5))
		p, err := parser.ReadParts(strings.NewReader(buildPartsMessage(5)))
		require.NoError(t, err)
		assert.Equal(t, 5, countParts(p))
	})

	t.Run("message over limit fails", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEParts(5))
		_, err := parser.ReadParts(strings.NewReader(buildPartsMessage(6)))
		require.Error(t, err)
		var limitErr *enmime.TooManyPartsError
		require.ErrorAs(t, err, &limitErr)
		assert.Equal(t, 5, limitErr.Limit)
		assert.Equal(t, "MIME message contains more than 5 parts", err.Error())
	})

	t.Run("zero disables the limit", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEParts(0))
		p, err := parser.ReadParts(strings.NewReader(buildPartsMessage(100)))
		require.NoError(t, err)
		assert.Equal(t, 100, countParts(p))
	})

	t.Run("limit includes nested containers", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEParts(5))
		p, err := parser.ReadParts(strings.NewReader(buildNestedPartsMessage()))
		require.NoError(t, err)
		assert.Equal(t, 5, countParts(p))

		parser = enmime.NewParser(enmime.MaxMIMEParts(4))
		_, err = parser.ReadParts(strings.NewReader(buildNestedPartsMessage()))
		assert.ErrorAs(t, err, new(*enmime.TooManyPartsError))
	})
}

func TestMaxMIMEPartsNotSkippedWhenMalformedPartsSkipped(t *testing.T) {
	// The limit is reached inside the nested container; SkipMalformedParts must not swallow
	// the error and continue parsing.
	parser := enmime.NewParser(
		enmime.MaxMIMEParts(3),
		enmime.SkipMalformedParts(true))
	_, err := parser.ReadParts(strings.NewReader(buildNestedPartsMessage()))
	assert.ErrorAs(t, err, new(*enmime.TooManyPartsError))
}

func TestMaxMIMEPartsEnvelope(t *testing.T) {
	// ReadEnvelope wraps the error; users must still be able to detect it with errors.As.
	parser := enmime.NewParser(enmime.MaxMIMEParts(3))
	_, err := parser.ReadEnvelope(strings.NewReader(buildPartsMessage(4)))
	require.ErrorAs(t, err, new(*enmime.TooManyPartsError))
	assert.Contains(t, err.Error(), "Failed to ReadParts")
}

// TestRFC2231LongFilenameSegments verifies that multi-segment RFC 2231 continuation parameters
// in Content-Disposition are assembled correctly, including non-UTF-8 charsets such as EUC-KR.
// Reproduces https://github.com/jhillyerd/enmime/issues/109
func TestRFC2231LongFilenameSegments(t *testing.T) {
	r := test.OpenTestData("parts", "long-filename-euckr.raw")
	root, err := enmime.ReadParts(r)
	if err != nil {
		t.Fatal(err)
	}
	// Navigate to the attachment part (second child of the root multipart).
	if root.FirstChild == nil {
		t.Fatal("expected multipart children")
	}
	attach := root.FirstChild.NextSibling
	if attach == nil {
		t.Fatal("expected attachment sibling part")
	}
	// Long Korean filename split across 5 continuation segments, including multibyte
	// EUC-KR characters deliberately broken across segment boundaries.
	want := "한국 파일 이름이 매우 긴 첨부 파일입니다.pdf"
	if attach.FileName != want {
		t.Errorf("FileName got %q, want %q", attach.FileName, want)
	}
	// No percent-encoding leftovers may survive assembly.
	if strings.Contains(attach.FileName, "%") {
		t.Errorf("FileName contains leftover percent-encoding: %q", attach.FileName)
	}
}

// TestRFC2047FilenameWithQuote verifies that an RFC 2047 encoded-word filename whose decoded
// payload contains a double quote does not swallow the remaining parameters of the
// Content-Disposition header. Reproduces https://github.com/jhillyerd/enmime/issues/384
func TestRFC2047FilenameWithQuote(t *testing.T) {
	tests := []struct {
		name string
		cd   string
		want string
	}{
		{
			"non-ASCII name with embedded quote",
			`attachment; filename="=?utf-8?B?6riI7KeA66y47J6QIi5wZGY=?="; size=8759; modification-date="Tue, 02 Dec 2025 04:34:59 GMT"`,
			`금지문자".pdf`,
		},
		{
			"ASCII name with embedded quote",
			`attachment; filename="=?utf-8?B?ZmlsZW5hbWUiLnBkZg==?="; size=8759`,
			`filename".pdf`,
		},
		{
			"plain non-ASCII name still works",
			`attachment; filename="=?utf-8?B?6riI7KeA66y47J6QLnBkZg==?="; size=8759`,
			`금지문자.pdf`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader("Content-Type: application/pdf\r\nContent-Disposition: " +
				tc.cd + "\r\n\r\nbody")
			root, err := enmime.ReadParts(r)
			if err != nil {
				t.Fatal(err)
			}
			if root.FileName != tc.want {
				t.Errorf("FileName got %q, want %q", root.FileName, tc.want)
			}
		})
	}
}

// TestFileModDate verifies that FileModDate is read from the modification-date parameter of
// Content-Disposition (RFC 2183), or from Content-Type if it is not there.
func TestFileModDate(t *testing.T) {
	tests := []struct {
		name  string
		ctype string
		cd    string
		want  time.Time
	}{
		{
			"example from RFC 2183",
			`image/jpeg`,
			`attachment; filename=genome.jpeg; modification-date="Wed, 12 Feb 1997 16:29:51 -0500"`,
			time.Date(1997, 2, 12, 21, 29, 51, 0, time.UTC),
		},
		{
			"named zone",
			`application/pdf`,
			`attachment; modification-date="Tue, 02 Dec 2025 04:34:59 GMT"`,
			time.Date(2025, 12, 2, 4, 34, 59, 0, time.UTC),
		},
		{
			"two-digit year without seconds",
			`application/pdf`,
			`attachment; modification-date="01 Feb 03 04:05 UTC"`,
			time.Date(2003, 2, 1, 4, 5, 0, 0, time.UTC),
		},
		{
			"Content-Disposition before Content-Type",
			`application/pdf; modification-date="01 Feb 03 04:05 UTC"`,
			`attachment; modification-date="Tue, 02 Dec 2025 04:34:59 GMT"`,
			time.Date(2025, 12, 2, 4, 34, 59, 0, time.UTC),
		},
		{
			"only in Content-Type",
			`application/pdf; modification-date="01 Feb 03 04:05 UTC"`,
			`attachment`,
			time.Date(2003, 2, 1, 4, 5, 0, 0, time.UTC),
		},
		{
			"upper-case month in Content-Type",
			`application/pdf; modification-date="01 OCT 03 04:05 GMT"`,
			`attachment`,
			time.Date(2003, 10, 1, 4, 5, 0, 0, time.UTC),
		},
		{
			"malformed in Content-Disposition, valid in Content-Type",
			`application/pdf; modification-date="01 Feb 03 04:05 UTC"`,
			`attachment; modification-date="yesterday"`,
			time.Date(2003, 2, 1, 4, 5, 0, 0, time.UTC),
		},
		{
			"PST",
			`application/pdf`,
			`attachment; modification-date="01 Feb 03 04:05 PST"`,
			time.Date(2003, 2, 1, 12, 5, 0, 0, time.UTC),
		},
		{
			"EDT with comment in Content-Type",
			`application/pdf; modification-date="Thu, 20 Jun 2002 09:55:06 EDT (EDT)"`,
			`attachment`,
			time.Date(2002, 6, 20, 13, 55, 6, 0, time.UTC),
		},
		{
			"zone name in comment",
			`application/pdf`,
			`attachment; modification-date="Thu, 20 Jun 2002 09:55:06 GMT (formerly EDT)"`,
			time.Date(2002, 6, 20, 9, 55, 6, 0, time.UTC),
		},
		{
			"tab before zone",
			`application/pdf`,
			"attachment; modification-date=\"01 Feb 03 04:05\tPST\"",
			time.Date(2003, 2, 1, 12, 5, 0, 0, time.UTC),
		},
		{
			"malformed",
			`application/pdf`,
			`attachment; modification-date="yesterday"`,
			time.Time{},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader("Content-Type: " + tc.ctype + "\r\nContent-Disposition: " +
				tc.cd + "\r\n\r\nbody")
			root, err := enmime.ReadParts(r)
			require.NoError(t, err)
			assert.WithinDuration(t, tc.want, root.FileModDate, 0)
		})
	}
}

// TestFileModDateRoundTrip verifies that the date written by Part.Encode is read back.
func TestFileModDateRoundTrip(t *testing.T) {
	p := enmime.NewPart("application/zip")
	p.Content = []byte("body")
	p.Disposition = "attachment"
	p.FileName = "stuff.zip"
	p.FileModDate = time.Date(2003, 2, 1, 4, 5, 0, 0, time.UTC)

	b := &strings.Builder{}
	require.NoError(t, p.Encode(b))
	root, err := enmime.ReadParts(strings.NewReader(b.String()))
	require.NoError(t, err)
	assert.WithinDuration(t, p.FileModDate, root.FileModDate, 0)
}

// TestFilenameQuotedPairs verifies the FileName of a parameter value that needs RFC 2047
// encoding to pass through the media type parser: the quoted-pair escapes of raw 8bit text are
// removed, as Go's mime package removes them, while the text of an encoded word is literal and
// keeps its backslashes. https://github.com/jhillyerd/enmime/pull/447
func TestFilenameQuotedPairs(t *testing.T) {
	tests := []struct {
		name string
		cd   string
		want string
	}{
		{
			"8bit name with escaped quote",
			`attachment; filename="é\"b.txt"`,
			`é"b.txt`,
		},
		{
			"8bit name with escaped backslash",
			`attachment; filename="é\\b.txt"`,
			`é\b.txt`,
		},
		{
			"8bit name with escaped special",
			`attachment; filename="é\\@b.txt"`,
			`é\@b.txt`,
		},
		{
			"8bit name with lone backslash before special, as Go's mime reads it",
			`attachment; filename="é\@b.txt"`,
			`é@b.txt`,
		},
		{
			"8bit name with escaped slash",
			`attachment; filename="é\/x.txt"`,
			`é/x.txt`,
		},
		{
			"8bit unescaped Windows path keeps its backslashes",
			`attachment; filename="é\dev\foo.txt"`,
			`é\dev\foo.txt`,
		},
		{
			"encoded word keeps the backslash in its text",
			`attachment; filename="=?utf-8?B?w6lcL3gudHh0?="`,
			`é\/x.txt`,
		},
		{
			"literal backslash before encoded word",
			`attachment; filename="raw\dev=?utf-8?B?w6lcL3gudHh0?="`,
			`raw\devé\/x.txt`,
		},
		{
			"8bit text before encoded word",
			`attachment; filename="pré=?utf-8?B?XEJmLnR4dA==?="`,
			`pré\Bf.txt`,
		},
		{
			"encoded whole pair with backslash in value",
			`attachment; =?UTF-8?Q?filename=3DC:=5Cfile.txt?=`,
			`C:\file.txt`,
		},
		{
			"encoded whole pair with 8bit escaped quote",
			`attachment; =?UTF-8?Q?filename=3D=22=C3=A9=5C=22b.txt=22?=`,
			`é"b.txt`,
		},
		{
			"RFC 2231 name is the reference",
			`attachment; filename*=utf-8''%C3%A9%5Cb.txt`,
			`é\b.txt`,
		},
		{
			"Q-encoded word keeps a lone backslash in its surface",
			`attachment; filename="=?utf-8?Q?=C3=A9\/x.txt?="`,
			`é\/x.txt`,
		},
		{
			"Q-encoded word surface with escaped backslashes",
			`attachment; filename="=?utf-8?q?a\\b\\@c=C3=A9.txt?="`,
			`a\b\@cé.txt`,
		},
		{
			"unquoted encoded word carrying a quote",
			`attachment; filename==?utf-8?B?aGIi?=`,
			`hb"`,
		},
		{
			"non-breaking space between encoded words is kept",
			"attachment; filename=\"=?UTF-8?Q?foo?=\u00a0=?UTF-8?Q?bar=5Cx.txt?=\"",
			"foo\u00a0bar\\x.txt",
		},
		{
			// The line-split form of an encoded whole pair reads the same: header text.
			"encoded whole pair split over adjacent words",
			`attachment; =?UTF-8?Q?filename=3D?= =?UTF-8?Q?=C3=A9=5C=2Fx.txt?=`,
			`é/x.txt`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := strings.NewReader("Content-Type: application/octet-stream\r\nContent-Disposition: " +
				tc.cd + "\r\n\r\nbody")
			root, err := enmime.ReadParts(r)
			if err != nil {
				t.Fatal(err)
			}
			if root.FileName != tc.want {
				t.Errorf("FileName got %q, want %q", root.FileName, tc.want)
			}
		})
	}
}

// buildDeepMessage returns a MIME message nesting depth multipart containers, the root one
// included, around a single text part.
func buildDeepMessage(depth int) string {
	var b strings.Builder
	for i := range depth {
		fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=B%d\r\n\r\n--B%d\r\n", i, i)
	}
	b.WriteString("Content-Type: text/plain\r\n\r\nbody\r\n")
	for i := depth - 1; i >= 0; i-- {
		fmt.Fprintf(&b, "--B%d--\r\n", i)
	}
	return b.String()
}

func TestReadEnvelopeNestedLongLines(t *testing.T) {
	body := strings.Repeat("x", 3*4096+1) +
		"\r--B0\r\n --B1\n--B2x\r\n\r\n\n\r\r\nend"
	for _, depth := range []int{3, 5} {
		t.Run(fmt.Sprintf("depth=%d", depth), func(t *testing.T) {
			message := strings.Replace(buildDeepMessage(depth), "body", body, 1)
			envelope, err := enmime.ReadEnvelope(strings.NewReader(message))
			require.NoError(t, err)
			assert.Empty(t, envelope.Errors)
			assert.Equal(t, body, envelope.Text)
			assert.Equal(t, depth, countParts(envelope.Root))
		})
	}
}

func BenchmarkReadEnvelopeDeepMultipart(b *testing.B) {
	body := strings.Repeat("x", 1<<20)
	for _, depth := range []int{256, 1024} {
		b.Run(fmt.Sprintf("depth=%d", depth), func(b *testing.B) {
			message := strings.Replace(buildDeepMessage(depth), "body", body, 1)
			b.SetBytes(int64(len(message)))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				envelope, err := enmime.ReadEnvelope(strings.NewReader(message))
				if err != nil {
					b.Fatal(err)
				}
				if envelope.Text != body || len(envelope.Errors) != 0 {
					b.Fatal("unexpected text or parse errors")
				}
			}
		})
	}
}

func TestMaxMIMEDepth(t *testing.T) {
	t.Run("message at limit parses", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEDepth(5))
		p, err := parser.ReadParts(strings.NewReader(buildDeepMessage(5)))
		require.NoError(t, err)
		assert.Equal(t, 5, countParts(p))
		assert.Empty(t, p.DepthMatchAll(func(p *enmime.Part) bool { return len(p.Errors) > 0 }))
	})

	t.Run("multipart over limit is kept unparsed", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEDepth(5))
		p, err := parser.ReadParts(strings.NewReader(buildDeepMessage(6)))
		require.NoError(t, err)
		// The sixth container is a leaf: the text part inside it is not parsed.
		assert.Equal(t, 5, countParts(p))
		deep := p.DepthMatchFirst(func(p *enmime.Part) bool { return p.Boundary == "B5" })
		require.NotNil(t, deep)
		assert.Nil(t, deep.FirstChild)
		assert.Contains(t, string(deep.Content), "--B5\r\nContent-Type: text/plain\r\n\r\nbody")
		require.Len(t, deep.Errors, 1)
		assert.Equal(t, enmime.ErrorNestingTooDeep, deep.Errors[0].Name)
	})

	t.Run("multipart over limit encodes unchanged", func(t *testing.T) {
		// Non-ASCII text in the unparsed part would make the encoder pick base64 or
		// quoted-printable, which RFC 2045 forbids for multiparts and which hides the
		// boundaries from a later parse.
		msg := strings.Replace(buildDeepMessage(6), "body", "bödy\xff", 1)
		p, err := enmime.NewParser(enmime.MaxMIMEDepth(5)).ReadParts(strings.NewReader(msg))
		require.NoError(t, err)
		var b strings.Builder
		require.NoError(t, p.Encode(&b))

		p, err = enmime.ReadParts(strings.NewReader(b.String()))
		require.NoError(t, err)
		assert.Equal(t, 6, countParts(p))
		deep := p.DepthMatchFirst(func(p *enmime.Part) bool { return p.Boundary == "B5" })
		require.NotNil(t, deep)
		assert.Equal(t, "8bit", deep.Header.Get("Content-Transfer-Encoding"))
	})

	t.Run("multipart from a ContentReader keeps base64", func(t *testing.T) {
		// Content streamed from a ContentReader is written as base64: the header must say so.
		body := "--B0\r\nContent-Type: text/plain\r\n\r\nbödy\r\n--B0--\r\n"
		p := &enmime.Part{
			ContentType:   "multipart/mixed",
			ContentReader: strings.NewReader(body),
		}
		var b strings.Builder
		require.NoError(t, p.Encode(&b))
		assert.Equal(t, "base64", p.Header.Get("Content-Transfer-Encoding"))
		assert.Contains(t, b.String(), base64.StdEncoding.EncodeToString([]byte(body))[:40])
	})

	t.Run("rest of the message parses", func(t *testing.T) {
		msg := "Content-Type: multipart/mixed; boundary=TOP\r\n\r\n" +
			"--TOP\r\nContent-Type: text/html\r\n\r\n<p>first</p>\r\n" +
			"--TOP\r\n" + buildDeepMessage(3) +
			"--TOP\r\nContent-Type: text/plain\r\n\r\nlast\r\n" +
			"--TOP--\r\n"
		parser := enmime.NewParser(enmime.MaxMIMEDepth(2))
		e, err := parser.ReadEnvelope(strings.NewReader(msg))
		require.NoError(t, err)
		assert.Equal(t, "<p>first</p>", e.HTML)
		assert.Contains(t, e.Text, "last")
		assert.NotContains(t, e.Text, "body")
		require.Len(t, e.Errors, 1)
		assert.Equal(t, enmime.ErrorNestingTooDeep, e.Errors[0].Name)
	})

	t.Run("zero disables the limit", func(t *testing.T) {
		parser := enmime.NewParser(enmime.MaxMIMEDepth(0))
		p, err := parser.ReadParts(strings.NewReader(buildDeepMessage(200)))
		require.NoError(t, err)
		assert.Equal(t, 200, countParts(p))
	})

	t.Run("disabled by default", func(t *testing.T) {
		p, err := enmime.ReadParts(strings.NewReader(buildDeepMessage(200)))
		require.NoError(t, err)
		assert.Equal(t, 200, countParts(p))
	})
}

func TestIsBase64CorruptInputError(t *testing.T) {
	corrupt := base64.CorruptInputError(4)
	testCases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"other error", io.EOF, false},
		{"bare", corrupt, true},
		{"pkg errors stack", errors.WithStack(corrupt), true},
		{"pkg errors wrap", errors.Wrap(corrupt, "decode"), true},
		{"fmt wrap", fmt.Errorf("decode: %w", corrupt), true},
		{"double wrap", fmt.Errorf("part: %w", errors.WithStack(corrupt)), true},
		{"wrapped other", fmt.Errorf("decode: %w", io.ErrUnexpectedEOF), false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := enmime.IsBase64CorruptInputError(tc.err); got != tc.want {
				t.Errorf("IsBase64CorruptInputError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
