package mailparse

import (
	"bytes"
	"strings"
	"testing"

	"github.com/emersion/go-imap"
)

func parseRaw(t *testing.T, raw string) (from, subject, text, htmlBody string) {
	t.Helper()

	section := &imap.BodySectionName{}
	msg := &imap.Message{Body: map[*imap.BodySectionName]imap.Literal{
		section: bytes.NewBufferString(strings.ReplaceAll(raw, "\n", "\r\n")),
	}}
	email, err := Parse(msg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return email.From, email.Subject, email.BodyText, email.BodyHTML
}

func TestParseSenderIgnoresDisplayName(t *testing.T) {
	tests := map[string]string{
		`Netflix <info@account.netflix.com>`:                      "info@account.netflix.com",
		`"info@account.netflix.com" <attacker@evil.example>`:      "attacker@evil.example",
		`=?UTF-8?Q?info=40account.netflix.com?= <a@evil.example>`: "a@evil.example",
		`a@evil.example, info@account.netflix.com`:                "",
		`not an address`: "",
	}
	for header, want := range tests {
		from, _, _, _ := parseRaw(t, "From: "+header+"\nSubject: s\n\nbody\n")
		if from != want {
			t.Errorf("From %q parsed as %q, want %q", header, from, want)
		}
	}
}

func TestParseNonUTF8Charsets(t *testing.T) {
	_, subject, text, _ := parseRaw(t, "From: a@b.com\n"+
		"Subject: =?windows-1252?Q?mettre_=E0_jour?=\n"+
		"Content-Type: text/plain; charset=windows-1252\n"+
		"Content-Transfer-Encoding: quoted-printable\n\nfoyer =E0 jour\n")
	if subject != "mettre à jour" || !strings.Contains(text, "foyer à jour") {
		t.Errorf("got subject %q, body %q", subject, text)
	}

	_, _, text, _ = parseRaw(t, "From: a@b.com\nSubject: s\n"+
		"Content-Type: text/plain; charset=x-unknown\n\nhttps://example.com/a\n")
	if !strings.Contains(text, "https://example.com/a") {
		t.Errorf("unknown charset lost the body: %q", text)
	}
}

func TestParseHTMLOnly(t *testing.T) {
	_, _, text, htmlBody := parseRaw(t, "From: a@b.com\nSubject: s\nContent-Type: text/html\n\n"+
		`<a href="https://www.netflix.com/account/update-primary-location?nftoken=A&amp;g=B">ok</a>`+"\n")
	links := ExtractHTMLLinks(htmlBody)
	want := "https://www.netflix.com/account/update-primary-location?nftoken=A&g=B"
	if text != "" || len(links) != 1 || links[0] != want {
		t.Errorf("text %q, links %v", text, links)
	}
}

func TestExtractLinksTrimsTrailingPunctuation(t *testing.T) {
	links := ExtractLinks("see https://example.com/a?g=1. Or https://example.com/b!")
	if len(links) != 2 || links[0] != "https://example.com/a?g=1" || links[1] != "https://example.com/b" {
		t.Errorf("got %v", links)
	}
}
