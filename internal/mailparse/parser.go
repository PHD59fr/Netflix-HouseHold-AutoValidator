package mailparse

import (
	"html"
	"io"
	"regexp"
	"strings"

	"netflix-household-validator/internal/models"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-message"
	// Registers decoders for non UTF-8 charsets (windows-1252, ISO-8859-x...).
	_ "github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"
	"github.com/google/uuid"
)

func Parse(msg *imap.Message) (*models.Email, error) {
	section := &imap.BodySectionName{}
	r := msg.GetBody(section)
	if r == nil {
		return nil, io.EOF
	}

	// An unknown charset is not fatal: the reader is still usable and the raw
	// bytes of ASCII content (such as links) are preserved.
	mr, err := mail.CreateReader(r)
	if err != nil && !message.IsUnknownCharset(err) {
		return nil, err
	}

	email := &models.Email{
		UID:          msg.Uid,
		InternalDate: msg.InternalDate,
		TraceID:      uuid.New().String(),
	}

	header := mr.Header

	// Only the real mailbox address counts, never the display name. Several
	// senders are ambiguous and therefore rejected.
	if from, err := header.AddressList("From"); err == nil && len(from) == 1 {
		email.From = from[0].Address
	}

	for fields := header.FieldsByKey("Authentication-Results"); fields.Next(); {
		email.AuthResults = append(email.AuthResults, fields.Value())
	}

	// Extract To (all addresses)
	if toList, err := header.AddressList("To"); err == nil {
		for _, addr := range toList {
			email.To = append(email.To, addr.Address)
		}
		if len(toList) > 0 {
			email.ToPrimary = toList[0].Address
		}
	}

	// Decode Subject. On an unknown charset the raw value is returned, which
	// simply will not match the expected subject.
	email.Subject, err = header.Subject()
	if err != nil && !message.IsUnknownCharset(err) {
		return nil, err
	}

	// Extract the text/plain and text/html bodies
	var plain, htmlBody strings.Builder
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		} else if err != nil && (p == nil || !message.IsUnknownCharset(err)) {
			return nil, err
		}

		h, ok := p.Header.(*mail.InlineHeader)
		if !ok {
			continue
		}
		contentType, _, err := h.ContentType()
		if err != nil {
			continue
		}

		var dst *strings.Builder
		switch contentType {
		case "text/plain":
			dst = &plain
		case "text/html":
			dst = &htmlBody
		default:
			continue
		}
		body, err := io.ReadAll(p.Body)
		if err != nil {
			continue
		}
		if dst.Len() > 0 {
			dst.WriteByte('\n')
		}
		dst.Write(body)
	}
	email.BodyText = plain.String()
	email.BodyHTML = htmlBody.String()

	return email, nil
}

var linkPattern = regexp.MustCompile(`https?://[^\s"'<>)\]]+`)

// ExtractLinks uses a regex to find all URLs in the given text. Trailing
// sentence punctuation is not part of the link.
func ExtractLinks(text string) []string {
	links := linkPattern.FindAllString(text, -1)
	for i := range links {
		links[i] = strings.TrimRight(links[i], ".,;:!?")
	}
	return links
}

// ExtractHTMLLinks finds the URLs of an HTML body, decoding entities such as
// &amp; first.
func ExtractHTMLLinks(body string) []string {
	return ExtractLinks(html.UnescapeString(body))
}
