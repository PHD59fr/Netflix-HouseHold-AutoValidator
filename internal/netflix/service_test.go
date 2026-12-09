package netflix

import (
	"context"
	"netflix-household-validator/internal/models"
	"testing"
	"time"
)

type MockBrowser struct {
	Result models.BrowserResult
	Err    error
}

func (m *MockBrowser) OpenUpdatePrimaryLocation(_ context.Context, _, _ string) (models.BrowserResult, error) {
	return m.Result, m.Err
}

func TestHandleEmail_FilterBySender(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultSuccess}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "wrong@sender.com",
		Subject:   "Test Subject",
		BodyText:  "https://www.netflix.com/account/update-primary-location?token=123",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome == OutcomeHandled {
		t.Error("Expected email to be rejected due to wrong sender")
	}
}

func TestHandleEmail_FilterBySubject(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Expected Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultSuccess}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "info@account.netflix.com",
		Subject:   "Wrong Subject",
		BodyText:  "https://www.netflix.com/account/update-primary-location?token=123",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome == OutcomeHandled {
		t.Error("Expected email to be rejected due to wrong subject")
	}
}

func TestHandleEmail_EmptyBody(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultSuccess}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "info@account.netflix.com",
		Subject:   "Test Subject",
		BodyText:  "",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome == OutcomeHandled {
		t.Error("Expected email to be rejected due to empty body")
	}
}

func TestHandleEmail_NoUpdateLink(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultSuccess}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "info@account.netflix.com",
		Subject:   "Test Subject",
		BodyText:  "Just some text without update-primary-location link",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome == OutcomeHandled {
		t.Error("Expected email to be rejected due to missing update-primary-location link")
	}
}

func TestHandleEmail_Success(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultSuccess}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:         "info@account.netflix.com",
		Subject:      "Test Subject",
		BodyText:     "Click here: https://www.netflix.com/account/update-primary-location?token=abc123",
		ToPrimary:    "user@example.com",
		TraceID:      "test-trace",
		InternalDate: time.Now(),
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome != OutcomeHandled {
		t.Error("Expected email to be handled successfully")
	}
}

func TestHandleEmail_BrowserResultExpired(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultExpired}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "info@account.netflix.com",
		Subject:   "Test Subject",
		BodyText:  "https://www.netflix.com/account/update-primary-location?token=abc",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome != OutcomeHandled {
		t.Error("Expected expired result to be treated as handled")
	}
}

func TestHandleEmail_BrowserResultAbort(t *testing.T) {
	cfg := &models.Config{
		TargetFrom:    "info@account.netflix.com",
		TargetSubject: "Test Subject",
	}

	mockBrowser := &MockBrowser{Result: models.ResultAbort}
	svc := NewService(mockBrowser, cfg)

	email := &models.Email{
		From:      "info@account.netflix.com",
		Subject:   "Test Subject",
		BodyText:  "https://www.netflix.com/account/update-primary-location?token=abc",
		ToPrimary: "user@example.com",
		TraceID:   "test-trace",
	}

	outcome := svc.HandleEmail(context.Background(), email)
	if outcome == OutcomeHandled {
		t.Error("Expected abort result to return false")
	}
}

func TestIsConfirmationLink(t *testing.T) {
	tests := map[string]bool{
		"https://www.netflix.com/account/update-primary-location?nftoken=a&g=b": true,
		"https://netflix.com/account/update-primary-location":                   true,
		"https://www.netflix.com/fr-be/account/update-primary-location":         true,
		"http://www.netflix.com/account/update-primary-location":                false,
		"http://169.254.169.254/latest/update-primary-location":                 false,
		"https://www.netflix.com.evil.example/account/update-primary-location":  false,
		"https://evil.example/account/update-primary-location":                  false,
		"https://www.netflix.com@evil.example/account/update-primary-location":  false,
		"https://user@www.netflix.com/account/update-primary-location":          false,
		"https://www.netflix.com:8443/account/update-primary-location":          false,
		"https://www.netflix.com/redirect?to=update-primary-location":           false,
	}
	for link, want := range tests {
		if got := isConfirmationLink(link); got != want {
			t.Errorf("isConfirmationLink(%q) = %t, want %t", link, got, want)
		}
	}
}

func TestHandleEmail_Outcomes(t *testing.T) {
	cfg := &models.Config{TargetFrom: "info@account.netflix.com", TargetSubject: "Foyer\u00a0: test"}
	const link = "https://www.netflix.com/account/update-primary-location?nftoken=a"

	tests := []struct {
		name    string
		browser MockBrowser
		email   models.Email
		want    Outcome
	}{
		{"html only", MockBrowser{Result: models.ResultSuccess}, models.Email{BodyHTML: `<a href="` + link + `">x</a>`}, OutcomeHandled},
		{"untrusted link", MockBrowser{Result: models.ResultSuccess}, models.Email{BodyText: "https://evil.example/update-primary-location"}, OutcomeIgnored},
		{"failure is retried", MockBrowser{Result: models.ResultFailed}, models.Email{BodyText: link}, OutcomeRetry},
		{"error is retried", MockBrowser{Err: context.DeadlineExceeded}, models.Email{BodyText: link}, OutcomeRetry},
		{"login is final", MockBrowser{Result: models.ResultAbort}, models.Email{BodyText: link}, OutcomeIgnored},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			email := tt.email
			email.From = "Info@Account.Netflix.com"
			email.Subject = "Foyer : test"
			if got := NewService(&tt.browser, cfg).HandleEmail(context.Background(), &email); got != tt.want {
				t.Errorf("outcome = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestHandleEmail_Options(t *testing.T) {
	const link = "https://www.netflix.com/account/update-primary-location?nftoken=a"
	base := models.Config{TargetFrom: "info@account.netflix.com", TargetSubject: "A"}
	dryRun, dkim, subjects := base, base, base
	dryRun.DryRun = true
	dkim.AuthServID = "mx.example.com"
	subjects.TargetSubjects = []string{"B"}

	tests := []struct {
		name    string
		cfg     models.Config
		subject string
		want    Outcome
	}{
		{"dry run never opens", dryRun, "A", OutcomeIgnored},
		{"missing DKIM", dkim, "A", OutcomeIgnored},
		{"second subject", subjects, "B", OutcomeHandled},
		{"unknown subject", subjects, "C", OutcomeIgnored},
	}
	for _, tt := range tests {
		email := &models.Email{From: base.TargetFrom, Subject: tt.subject, BodyText: link}
		got := NewService(&MockBrowser{Result: models.ResultSuccess}, &tt.cfg).HandleEmail(context.Background(), email)
		if got != tt.want {
			t.Errorf("%s: outcome = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMaskAddress(t *testing.T) {
	for address, want := range map[string]string{"user@example.com": "u***@example.com", "": "***", "nope": "***"} {
		if got := maskAddress(address); got != want {
			t.Errorf("maskAddress(%q) = %q, want %q", address, got, want)
		}
	}
}
