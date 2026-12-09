package models

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Config represents the application configuration
type Config struct {
	Email         EmailConfig `yaml:"email"`
	TargetFrom    string      `yaml:"targetFrom"`
	TargetSubject string      `yaml:"targetSubject"`
	// TargetSubjects lists further accepted subjects.
	TargetSubjects []string `yaml:"targetSubjects"`
	// SuccessPhrases adds confirmation texts for other account languages.
	SuccessPhrases []string `yaml:"successPhrases"`
	// AlertWebhook receives a text POST when something needs attention.
	AlertWebhook string `yaml:"alertWebhook"`
	// AuthServID, when set, requires a netflix.com DKIM pass reported by this
	// server in Authentication-Results.
	AuthServID string `yaml:"authServID"`
	// DryRun checks emails and links without opening them.
	DryRun bool `yaml:"dryRun"`
}

// Subjects returns every accepted subject.
func (c *Config) Subjects() []string {
	var subjects []string
	for _, subject := range append([]string{c.TargetSubject}, c.TargetSubjects...) {
		if strings.TrimSpace(subject) != "" {
			subjects = append(subjects, subject)
		}
	}
	return subjects
}

// EmailConfig represents IMAP email configuration
type EmailConfig struct {
	Imap     string `yaml:"imap"`
	Login    string `yaml:"login"`
	Password string `yaml:"password"`
	MailBox  string `yaml:"mailbox"`
}

// Validate refuses to start with an incomplete configuration instead of
// spinning forever on connection errors with empty credentials.
func (c *Config) Validate() error {
	required := []struct {
		name  string
		value string
	}{
		{"email.imap", c.Email.Imap},
		{"email.login", c.Email.Login},
		{"email.password", c.Email.Password},
		{"email.mailbox", c.Email.MailBox},
		{"targetFrom", c.TargetFrom},
		{"targetSubject", strings.Join(c.Subjects(), "")},
	}

	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("missing required configuration: %s", field.name)
		}
	}

	if _, _, err := net.SplitHostPort(c.Email.Imap); err != nil {
		return fmt.Errorf("invalid email.imap %q: expected host:port: %w", c.Email.Imap, err)
	}

	if c.AlertWebhook != "" {
		u, err := url.Parse(c.AlertWebhook)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			// The value is not echoed: it may hold a secret.
			return fmt.Errorf("invalid alertWebhook: expected an http(s) URL")
		}
	}

	return nil
}
