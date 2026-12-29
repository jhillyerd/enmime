package stringutil_test

import (
	"net/mail"
	"testing"

	"github.com/jhillyerd/enmime/v2/internal/stringutil"
)

func TestJoinAddressEmpty(t *testing.T) {
	got := stringutil.JoinAddress(make([]mail.Address, 0))
	if got != "" {
		t.Errorf("Empty list got: %q, wanted empty string", got)
	}
}

func TestJoinAddressSingle(t *testing.T) {
	input := []mail.Address{
		{Name: "", Address: "one@bar.com"},
	}
	want := "<one@bar.com>"
	got := stringutil.JoinAddress(input)
	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}

	input = []mail.Address{
		{Name: "one name", Address: "one@bar.com"},
	}
	want = `"one name" <one@bar.com>`
	got = stringutil.JoinAddress(input)
	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}
}

func TestJoinAddressMany(t *testing.T) {
	input := []mail.Address{
		{Name: "one", Address: "one@bar.com"},
		{Name: "", Address: "two@foo.com"},
		{Name: "three", Address: "three@baz.com"},
	}
	want := `"one" <one@bar.com>, <two@foo.com>, "three" <three@baz.com>`
	got := stringutil.JoinAddress(input)
	if got != want {
		t.Errorf("got: %q, want: %q", got, want)
	}
}

func TestFormatAddress(t *testing.T) {
	testData := []struct {
		name string
		want string
	}{
		{``, `<a@example.com>`},
		{`Jose`, `"Jose" <a@example.com>`},
		{`DOMAIN\Jose`, `"DOMAIN\\Jose" <a@example.com>`},
		{`José`, `=?utf-8?q?Jos=C3=A9?= <a@example.com>`},
		{`José, Ana`, `=?utf-8?b?Sm9zw6ksIEFuYQ==?= <a@example.com>`},
		{`DOMAIN\José`, `=?utf-8?b?RE9NQUlOXEpvc8Op?= <a@example.com>`},
		{`=?utf-8?q?\`, `"=?utf-8?q?\\" <a@example.com>`},
	}
	for _, tc := range testData {
		t.Run(tc.name, func(t *testing.T) {
			got := stringutil.FormatAddress(mail.Address{Name: tc.name, Address: "a@example.com"})
			if got != tc.want {
				t.Errorf("got: %q, want: %q", got, tc.want)
			}
			parsed, err := mail.ParseAddress(got)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Name != tc.name {
				t.Errorf("parsed name: %q, want: %q", parsed.Name, tc.name)
			}
		})
	}
}

func TestCommaDelimitedAddressLists(t *testing.T) {
	testData := []struct {
		have string
		want string
	}{
		{
			have: `"Joe @ Company" <joe@company.com> <other@company.com>`,
			want: `"Joe @ Company" <joe@company.com>, <other@company.com>`,
		},
		{
			have: `Joe Company <joe@company.com> <other@company.com>`,
			want: `Joe Company <joe@company.com>, <other@company.com>`,
		},
		{
			have: `Joe Company:Joey <joe@company.com> John <other@company.com>;`,
			want: `Joe Company:Joey <joe@company.com>, John <other@company.com>;`,
		},
		{
			have: `Joe Company:Joey <joe@company.com> John <other@company.com>; Jimmy John <jimmy.john@company.com>`,
			want: `Joe Company:Joey <joe@company.com>, John <other@company.com>;, Jimmy John <jimmy.john@company.com>`,
		},
		{
			have: `Joe Company <joe@company.com> John Company <other@company.com>`,
			want: `Joe Company <joe@company.com>, John Company <other@company.com>`,
		},
		{
			have: `Joe Company <joe@company.com>,John Company <other@company.com>`,
			want: `Joe Company <joe@company.com>,John Company <other@company.com>`,
		},
		{
			have: `joe@company.com other@company.com`,
			want: `joe@company.com, other@company.com`,
		},
		{
			have: `Jimmy John <jimmy.john@company.com> joe@company.com other@company.com`,
			want: `Jimmy John <jimmy.john@company.com>, joe@company.com, other@company.com`,
		},
		{
			have: `Jimmy John <jimmy.john@company.com> joe@company.com John Company <other@company.com>`,
			want: `Jimmy John <jimmy.john@company.com>, joe@company.com, John Company <other@company.com>`,
		},
		{
			have: `<boss@nil.test> "Giant; \"Big\" Box" <sysservices@example.net>`,
			want: `<boss@nil.test>, "Giant; \"Big\" Box" <sysservices@example.net>`,
		},
		{
			have: `A Group:Ed Jones <c@a.test>,joe@where.test,John <jdoe@one.test>;`,
			want: `A Group:Ed Jones <c@a.test>,joe@where.test,John <jdoe@one.test>;`,
		},
		{
			have: `A Group:Ed Jones <c@a.test> joe@where.test John <jdoe@one.test>;`,
			want: `A Group:Ed Jones <c@a.test>, joe@where.test, John <jdoe@one.test>;`,
		},
		{
			have: `Undisclosed recipients:; a@example.com;b@example.com`,
			want: `Undisclosed recipients:;, a@example.com,b@example.com`,
		},
		{
			have: `Team: a@example.com, b@example.com;, c@example.com;`,
			want: `Team: a@example.com, b@example.com;, c@example.com`,
		},
		{
			have: `Alice (role:admin) <alice@example.com>;bob@example.com`,
			want: `Alice (role:admin) <alice@example.com>,bob@example.com`,
		},
		{
			have: `Team: Alice <alice@example .com>; (team)`,
			want: `Team: Alice <alice@example.com>; (team)`,
		},
		{
			have: `Team: a@example.com; (team \) b@example.com) c@example.com`,
			want: `Team: a@example.com; (team \) b@example.com), c@example.com`,
		},
		{
			have: "a@example.com;b@example.com",
			want: "a@example.com,b@example.com",
		},
		{
			have: "a@example.com (A) b@example.com (B)",
			want: "a@example.com (A), b@example.com (B)",
		},
		{
			have: "a@example.com (A); b@example.com (B)",
			want: "a@example.com (A), b@example.com (B)",
		},
		{
			have: `a@example.com (A \) b) b@example.com`,
			want: `a@example.com (A \) b), b@example.com`,
		},
		{
			have: "a@example.com ; b@example.com ;",
			want: "a@example.com , b@example.com ",
		},
		{
			have: "a@example.com;;b@example.com;; c@example.com ; ;d@example.com;;",
			want: "a@example.com,b@example.com, c@example.com ,d@example.com",
		},
		{
			have: "Team: a@example.com (A) ; b@example.com",
			want: "Team: a@example.com (A) ;, b@example.com",
		},
		{
			have: `"Joe @ Company" <joe@company.com>;<other@company.com>`,
			want: `"Joe @ Company" <joe@company.com>,<other@company.com>`,
		},
		{
			have: `"Joe @ Company" <joe@company.com >;<other@company.com>`,
			want: `"Joe @ Company" <joe@company.com>,<other@company.com>`,
		},
		{
			have: `"Joe @ Company" <joe@company.com>;<other@company.com     >`,
			want: `"Joe @ Company" <joe@company.com>,<other@company.com>`,
		},
		{
			have: `"Joe @ Company" <joe@company.com>;<  other@company.com>`,
			want: `"Joe @ Company" <joe@company.com>,<other@company.com>`,
		},
		{
			have: `"Joe @ Company" <  joe@company.com  >;< other@company.com     >`,
			want: `"Joe @ Company" <joe@company.com>,<other@company.com>`,
		},
		{
			have: `joe@company.com <joe@company.com>`,
			want: `"joe@company.com" <joe@company.com>`,
		},
		{
			have: `joe@company.com<joe@company.com>`,
			want: `"joe@company.com" <joe@company.com>`,
		},
		{
			have: `Joe joe@company.com <joe@company.com>`,
			want: `"Joe joe@company.com" <joe@company.com>`,
		},
		{
			have: `joe@[::ffff:192.0.2.1] <joe@company.com>`,
			want: `"joe@[::ffff:192.0.2.1]" <joe@company.com>`,
		},
		{
			have: `Team: joe@[IPv6:2001:db8::1] <joe@company.com>;`,
			want: `Team: "joe@[IPv6:2001:db8::1]" <joe@company.com>;`,
		},
		{
			have: `Joe <joe@company.com>, other@company.com <other@company.com>; third@company.com <third@company.com>`,
			want: `Joe <joe@company.com>, "other@company.com" <other@company.com>, "third@company.com" <third@company.com>`,
		},
		{
			have: `Team: joe@company.com <joe@company.com>;`,
			want: `Team: "joe@company.com" <joe@company.com>;`,
		},
		{
			have: `joe@company.com (Joe) <other@company.com>`,
			want: `joe@company.com (Joe), <other@company.com>`,
		},
	}
	for _, tt := range testData {
		t.Run(tt.have, func(t *testing.T) {
			v := stringutil.EnsureCommaDelimitedAddresses(tt.have)
			if tt.want != v {
				t.Errorf("got: %q\nwant: %q", v, tt.want)
			}
		})
	}
}
