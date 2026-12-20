package enmime_test

import (
	"bytes"
	"fmt"
	"net/mail"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jhillyerd/enmime/v2"
)

// ExampleBuilder illustrates how to build and send a MIME encoded message.
func ExampleBuilder() {
	// Create an `SMTPSender` which relies on Go's built-in net/smtp package. Advanced users may
	// provide their own implementation of `Sender`, or mock it in unit tests.
	// For example:
	//
	// smtpHost := "smtp.relay.host:25"
	// smtpAuth := smtp.PlainAuth("", "user", "pw", "host")
	// sender := enmime.NewSMTP(smtpHost, smtpAuth)

	// Instead, we use a fake sender which prints to stdout:
	sender := &stdoutSender{}

	// MailBuilder is (mostly) immutable, each method below returns a new MailBuilder without
	// modifying the original.
	master := enmime.Builder().
		From("Do Not Reply", "noreply@inbucket.org").
		Subject("Inbucket Newsletter").
		Text([]byte("Text body")).
		HTML([]byte("<p>HTML body</p>"))

	// Force stable output for testing; not needed in production.
	master = master.RandSeed(1).Date(time.Date(2024, 1, 1, 13, 14, 15, 16, time.UTC))

	msg := master.To("Esteemed Customer", "user1@inbucket.org")
	err := msg.Send(sender)
	if err != nil {
		panic(err)
	}

	msg = master.To("Another Customer", "user2@inbucket.org")
	err = msg.Send(sender)
	if err != nil {
		panic(err)
	}

	// Output:
	// MAIL FROM:<noreply@inbucket.org>
	// RCPT TO:<user1@inbucket.org>
	// DATA
	// Content-Type: multipart/alternative;
	//  boundary=enmime-52fdfc07-2182-454f-963f-5f0f9a621d72
	// Date: Mon, 01 Jan 2024 13:14:15 +0000
	// From: "Do Not Reply" <noreply@inbucket.org>
	// Mime-Version: 1.0
	// Subject: Inbucket Newsletter
	// To: "Esteemed Customer" <user1@inbucket.org>
	//
	// --enmime-52fdfc07-2182-454f-963f-5f0f9a621d72
	// Content-Type: text/plain; charset=utf-8
	//
	// Text body
	// --enmime-52fdfc07-2182-454f-963f-5f0f9a621d72
	// Content-Type: text/html; charset=utf-8
	//
	// <p>HTML body</p>
	// --enmime-52fdfc07-2182-454f-963f-5f0f9a621d72--
	//
	// MAIL FROM:<noreply@inbucket.org>
	// RCPT TO:<user2@inbucket.org>
	// DATA
	// Content-Type: multipart/alternative;
	//  boundary=enmime-037c4d7b-bb04-47d1-a2c6-4981855ad868
	// Date: Mon, 01 Jan 2024 13:14:15 +0000
	// From: "Do Not Reply" <noreply@inbucket.org>
	// Mime-Version: 1.0
	// Subject: Inbucket Newsletter
	// To: "Another Customer" <user2@inbucket.org>
	//
	// --enmime-037c4d7b-bb04-47d1-a2c6-4981855ad868
	// Content-Type: text/plain; charset=utf-8
	//
	// Text body
	// --enmime-037c4d7b-bb04-47d1-a2c6-4981855ad868
	// Content-Type: text/html; charset=utf-8
	//
	// <p>HTML body</p>
	// --enmime-037c4d7b-bb04-47d1-a2c6-4981855ad868--
}

func ExampleReadEnvelope() {
	// Open a sample message file.
	r, err := os.Open("testdata/mail/qp-utf8-header.raw")
	if err != nil {
		fmt.Print(err)
		return
	}

	// Parse message body with enmime.
	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// Headers can be retrieved via Envelope.GetHeader(name).
	fmt.Printf("From: %v\n", env.GetHeader("From"))

	// Address-type headers can be parsed into a list of decoded mail.Address structs.
	alist, _ := env.AddressList("To")
	for _, addr := range alist {
		fmt.Printf("To: %s <%s>\n", addr.Name, addr.Address)
	}

	// enmime can decode quoted-printable headers.
	fmt.Printf("Subject: %v\n", env.GetHeader("Subject"))

	// The plain text body is available as mime.Text.
	fmt.Printf("Text Body: %v chars\n", len(env.Text))

	// The HTML body is stored in mime.HTML.
	fmt.Printf("HTML Body: %v chars\n", len(env.HTML))

	// mime.Inlines is a slice of inlined attacments.
	fmt.Printf("Inlines: %v\n", len(env.Inlines))

	// mime.Attachments contains the non-inline attachments.
	fmt.Printf("Attachments: %v\n", len(env.Attachments))

	// Output:
	// From: James Hillyerd <jamehi03@jamehi03lx.noa.com>, André Pirard <PIRARD@vm1.ulg.ac.be>
	// To: Mirosław Marczak <marczak@inbucket.com>
	// Subject: MIME UTF8 Test ¢ More Text
	// Text Body: 1300 chars
	// HTML Body: 1736 chars
	// Inlines: 0
	// Attachments: 0
}

// ExampleEnvelope demonstrates the relationship between Envelope and Parts.
func ExampleEnvelope() {
	// Create sample message in memory
	raw := `From: user@inbucket.org
Subject: Example message
Content-Type: multipart/alternative; boundary=Enmime-100

--Enmime-100
Content-Type: text/plain
X-Comment: part1

hello!
--Enmime-100
Content-Type: text/html
X-Comment: part2

<b>hello!</b>
--Enmime-100
Content-Type: text/plain
Content-Disposition: attachment;
filename=hi.txt
X-Comment: part3

hello again!
--Enmime-100--
`

	// Parse message body with enmime.ReadEnvelope
	r := strings.NewReader(raw)
	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// The root Part contains the message header, which is also available via the
	// Envelope.GetHeader() method.
	fmt.Printf("Root Part Subject: %q\n", env.Root.Header.Get("Subject"))
	fmt.Printf("Envelope Subject: %q\n", env.GetHeader("Subject"))
	fmt.Println()

	// The text from part1 is consumed and placed into the Envelope.Text field.
	fmt.Printf("Text Content: %q\n", env.Text)

	// But part1 is also available as a child of the root Part.  Only the headers may be accessed,
	// because the content has been consumed.
	part1 := env.Root.FirstChild
	fmt.Printf("Part 1 X-Comment: %q\n", part1.Header.Get("X-Comment"))
	fmt.Println()

	// The HTML from part2 is consumed and placed into the Envelope.HTML field.
	fmt.Printf("HTML Content: %q\n", env.HTML)

	// And part2 is available as the second child of the root Part. Only the headers may be
	// accessed, because the content has been consumed.
	part2 := env.Root.FirstChild.NextSibling
	fmt.Printf("Part 2 X-Comment: %q\n", part2.Header.Get("X-Comment"))
	fmt.Println()

	// Because part3 has a disposition of attachment, it is added to the Envelope.Attachments
	// slice
	fmt.Printf("Attachment 1 X-Comment: %q\n", env.Attachments[0].Header.Get("X-Comment"))

	// And is still available as the third child of the root Part
	part3 := env.Root.FirstChild.NextSibling.NextSibling
	fmt.Printf("Part 3 X-Comment: %q\n", part3.Header.Get("X-Comment"))

	// The content of Attachments, Inlines and OtherParts are available as a slice of bytes
	fmt.Printf("Part 3 Content: %q\n", part3.Content)

	// part3 contained a malformed header line, enmime has attached an Error to it
	p3error := part3.Errors[0]
	fmt.Println(p3error.Error())
	fmt.Println()

	// All Part errors are collected and placed into Envelope.Errors
	fmt.Println("Envelope errors:")
	for _, e := range env.Errors {
		fmt.Println(e.Error())
	}

	// Output:
	// Root Part Subject: "Example message"
	// Envelope Subject: "Example message"
	//
	// Text Content: "hello!"
	// Part 1 X-Comment: "part1"
	//
	// HTML Content: "<b>hello!</b>"
	// Part 2 X-Comment: "part2"
	//
	// Attachment 1 X-Comment: "part3"
	// Part 3 X-Comment: "part3"
	// Part 3 Content: "hello again!"
	// [W] Malformed Header: Continued line "filename=hi.txt" was not indented
	//
	// Envelope errors:
	// [W] Malformed Header: Continued line "filename=hi.txt" was not indented
}

func ExampleEnvelope_GetHeaderKeys() {
	// Open a sample message file.
	r, err := os.Open("testdata/mail/qp-utf8-header.raw")
	if err != nil {
		fmt.Print(err)
		return
	}

	// Parse message with enmime.
	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// A list of headers is retrieved via Envelope.GetHeaderKeys().
	headers := env.GetHeaderKeys()
	sort.Strings(headers)

	// Print each header, key and value.
	for _, header := range headers {
		fmt.Printf("%s: %v\n", header, env.GetHeader(header))
	}

	// Output:
	// Content-Type: multipart/alternative; boundary="------------020203040006070307010003"
	// Date: Fri, 19 Oct 2012 12:22:49 -0700
	// From: James Hillyerd <jamehi03@jamehi03lx.noa.com>, André Pirard <PIRARD@vm1.ulg.ac.be>
	// Message-Id: <5081A889.3020108@jamehi03lx.noa.com>
	// Mime-Version: 1.0
	// Sender: André Pirard <PIRARD@vm1.ulg.ac.be>
	// Subject: MIME UTF8 Test ¢ More Text
	// To: "Mirosław Marczak" <marczak@inbucket.com>
	// User-Agent: Mozilla/5.0 (Windows NT 6.1; WOW64; rv:16.0) Gecko/20121010 Thunderbird/16.0.1
}

type stdoutSender struct{}

func (s *stdoutSender) Send(from string, tos []string, msg []byte) error {
	fmt.Printf("MAIL FROM:<%v>\n", from)
	for _, to := range tos {
		fmt.Printf("RCPT TO:<%v>\n", to)
	}

	fmt.Println("DATA")
	lines := bytes.SplitSeq(msg, []byte{'\r'})
	for line := range lines {
		line = bytes.Trim(line, "\r\n")
		fmt.Println(string(line))
	}

	return nil
}

// ExampleEnvelope_Send illustrates forwarding a parsed message: read an envelope, edit its address
// headers, and transmit it through a Sender without rebuilding the message.
func ExampleEnvelope_Send() {
	// Parse a message received from somewhere else.
	r, err := os.Open("testdata/mail/attachment.raw")
	if err != nil {
		fmt.Print(err)
		return
	}
	defer r.Close()

	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// Rewrite the address headers; the part tree is left untouched.
	if err := env.SetHeader("From", []string{"Forwarded By <forwarder@inbucket.org>"}); err != nil {
		fmt.Print(err)
		return
	}
	if err := env.SetHeader("To", []string{"Original Recipient <greg@inbucket.com>"}); err != nil {
		fmt.Print(err)
		return
	}

	// Instead of a fake sender printing to stdout, use a real one:
	// sender := enmime.NewSMTP("smtp.relay.host:25", nil)
	sender := &stdoutSender{}

	// Send uses the From address as the envelope reverse-path, and the To, Cc and Bcc headers as
	// recipients.  An explicit reverse-path can be provided with SendWithReversePath.
	if err := env.Send(sender); err != nil {
		fmt.Print(err)
		return
	}

	// Output:
	// MAIL FROM:<forwarder@inbucket.org>
	// RCPT TO:<greg@inbucket.com>
	// DATA
	// Content-Type: multipart/mixed; boundary=Enmime-Test-100
	// Date: Thu, 18 Oct 2012 22:48:39 -0700
	// From: Forwarded By <forwarder@inbucket.org>
	// Message-Id: <07B7061D-2676-487E-942E-C341CE4D13DC@makita.skynet>
	// Mime-Version: 1.0
	// Subject: Attachment
	// To: Original Recipient <greg@inbucket.com>
	//
	// --Enmime-Test-100
	// Content-Type: text/plain; charset=us-ascii
	//
	// A text section
	// --Enmime-Test-100
	// Content-Disposition: attachment; filename=test.html
	// Content-Type: text/html; charset=utf-8; name=test.html
	//
	// <html>
	// --Enmime-Test-100--
}

// ExampleEnvelope_SetAddressHeader illustrates editing an address header on a parsed message before
// sending it.  Unlike SetHeader, the addresses keep their own formatting, so non-ASCII display names
// are encoded as RFC 2047 encoded-words without wrapping the address list itself.
func ExampleEnvelope_SetAddressHeader() {
	r, err := os.Open("testdata/mail/mime-mixed.raw")
	if err != nil {
		fmt.Print(err)
		return
	}
	defer r.Close()

	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// Replace the To header with a mix of ASCII and non-ASCII display names.
	err = env.SetAddressHeader("To", []*mail.Address{
		{Name: "Bob", Address: "bob@example.com"},
		{Name: "Patrik Fältström", Address: "paf@example.com"},
	})
	if err != nil {
		fmt.Print(err)
		return
	}

	// The stored value is ASCII-safe; GetHeader would decode the encoded-word back to UTF-8.
	fmt.Println(env.Root.Header.Get("To"))
	for _, addr := range mustAddresses(env.AddressList("To")) {
		fmt.Printf("%s <%s>\n", addr.Name, addr.Address)
	}

	// Send transmits the untouched part tree with the new header; From supplies the reverse-path.
	sender := &mockSender{}
	if err := env.Send(sender); err != nil {
		fmt.Print(err)
		return
	}
	fmt.Printf("reverse-path: %s, recipients: %v\n", sender.from, sender.to)

	// Output:
	// Bob <bob@example.com>, =?utf-8?q?Patrik_F=C3=A4ltstr=C3=B6m?= <paf@example.com>
	// Bob <bob@example.com>
	// Patrik Fältström <paf@example.com>
	// reverse-path: jamehi03@jamehi03lx.noa.com, recipients: [bob@example.com paf@example.com]
}

// mustAddresses unwraps the error from Envelope.AddressList for the example above.
func mustAddresses(addrs []*mail.Address, err error) []*mail.Address {
	if err != nil {
		panic(err)
	}
	return addrs
}

func ExampleEnvelope_GetOrderedHeaderKeys() {
	// Open a sample message file.
	r, err := os.Open("testdata/mail/qp-utf8-header.raw")
	if err != nil {
		fmt.Print(err)
		return
	}

	// Parse message with enmime.
	env, err := enmime.ReadEnvelope(r)
	if err != nil {
		fmt.Print(err)
		return
	}

	// Unlike GetHeaderKeys, the keys come back in the order they appear in the message.
	for _, key := range env.GetOrderedHeaderKeys() {
		fmt.Println(key)
	}

	// Output:
	// Message-Id
	// Date
	// From
	// Sender
	// User-Agent
	// Mime-Version
	// To
	// Subject
	// Content-Type
}
