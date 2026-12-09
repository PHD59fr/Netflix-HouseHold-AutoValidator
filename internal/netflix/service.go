package netflix

import (
	"context"
	"slices"
	"strings"

	"netflix-household-validator/internal/logging"
	"netflix-household-validator/internal/mailparse"
	"netflix-household-validator/internal/models"
	"netflix-household-validator/internal/notify"
)

// Outcome tells the caller what to do with an email.
type Outcome int

const (
	// OutcomeIgnored means the email will never be actionable.
	OutcomeIgnored Outcome = iota
	// OutcomeHandled means the link was dealt with: mark the email as seen.
	OutcomeHandled
	// OutcomeRetry means a transient failure: the email may be tried again.
	OutcomeRetry
)

type Service struct {
	browser Browser
	config  *models.Config
}

// NewService creates a new instance of the Netflix Service with the provided browser and configuration
func NewService(browser Browser, cfg *models.Config) *Service {
	return &Service{
		browser: browser,
		config:  cfg,
	}
}

// HandleEmail processes the given email, applying filters and using the browser to handle valid emails.
func (s *Service) HandleEmail(ctx context.Context, email *models.Email) Outcome {
	locallog := logging.Log.WithField("trace_id", email.TraceID)

	// Filter by sender
	if !strings.EqualFold(email.From, s.config.TargetFrom) {
		locallog.Infof("Email received from %s, skip ...", email.From)
		return OutcomeIgnored
	}

	// Filter by subject, treating non-breaking and repeated spaces as one space
	subject := normalizeSpaces(email.Subject)
	if !slices.ContainsFunc(s.config.Subjects(), func(accepted string) bool {
		return normalizeSpaces(accepted) == subject
	}) {
		locallog.Infof("Email subject not recognized: %s", email.Subject)
		return OutcomeIgnored
	}

	if s.config.AuthServID != "" && !passesDKIM(email.AuthResults, s.config.AuthServID) {
		locallog.Warn("No netflix.com DKIM pass from the expected server, skip ...")
		notify.Send(s.config.AlertWebhook, "A Netflix email failed the DKIM check and was not opened.")
		return OutcomeIgnored
	}

	link := findConfirmationLink(email, func(rejected string) {
		locallog.Warnf("Refusing to open untrusted link: %s", sanitizeURL(rejected))
		notify.Send(s.config.AlertWebhook, "A link in a Netflix email was refused as untrusted. Check the logs.")
	})
	if link == "" {
		locallog.Info("No update-primary-location link found in email")
		return OutcomeIgnored
	}

	locallog.Infof("Email received for %s", maskAddress(email.ToPrimary))

	if s.config.DryRun {
		locallog.Infof("Dry run: would open %s", sanitizeURL(link))
		return OutcomeIgnored
	}

	// Open link with browser
	result, err := s.browser.OpenUpdatePrimaryLocation(ctx, link, email.TraceID)
	if err != nil {
		locallog.WithError(err).Error("Browser error")
		return OutcomeRetry
	}

	switch result {
	case models.ResultSuccess, models.ResultExpired:
		return OutcomeHandled
	case models.ResultAbort:
		// Netflix asks for a login: trying again cannot help.
		notify.Send(s.config.AlertWebhook, "Netflix asks for a login: confirm your household manually.")
		return OutcomeIgnored
	default:
		return OutcomeRetry
	}
}

// findConfirmationLink returns the first trusted confirmation link, preferring
// the plain text body over the HTML one.
func findConfirmationLink(email *models.Email, reject func(string)) string {
	links := append(mailparse.ExtractLinks(email.BodyText), mailparse.ExtractHTMLLinks(email.BodyHTML)...)
	for _, link := range links {
		if !strings.Contains(link, "update-primary-location") {
			continue
		}
		if isConfirmationLink(link) {
			return link
		}
		reject(link)
	}
	return ""
}

func normalizeSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// maskAddress keeps enough of a recipient to tell accounts apart.
func maskAddress(address string) string {
	local, domain, found := strings.Cut(address, "@")
	if !found || local == "" {
		return "***"
	}
	return string([]rune(local)[:1]) + "***@" + domain
}
