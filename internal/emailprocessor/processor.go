package emailprocessor

import (
	"context"
	"fmt"
	"netflix-household-validator/internal/mailparse"
	"time"

	imapclient "netflix-household-validator/internal/imap"
	"netflix-household-validator/internal/logging"
	"netflix-household-validator/internal/models"

	"netflix-household-validator/internal/netflix"
)

// EmailValidityWindow Netflix typically sends verification emails immediately,so a 15-minute window is reasonable to
// account for delays without processing stale emails.
const EmailValidityWindow = 15 * time.Minute

// ProcessingStats tracks email processing statistics for a cycle
type ProcessingStats struct {
	Total     int
	Processed int
	Ignored   int
	Failed    int
}

type Processor struct {
	imapClient     imapclient.Client
	netflixService *netflix.Service
}

// NewProcessor creates a new Processor instance with the provided IMAP client and Netflix service
func NewProcessor(imapClient imapclient.Client, netflixService *netflix.Service) *Processor {
	return &Processor{
		imapClient:     imapClient,
		netflixService: netflixService,
	}
}

// ProcessEmail orchestrates the complete email processing workflow:
// fetch → parse → validate age → handle → mark as seen
// An error with OutcomeRetry means the message could not be fetched.
func (p *Processor) ProcessEmail(ctx context.Context, uid uint32) (netflix.Outcome, error) {
	if err := ctx.Err(); err != nil {
		return netflix.OutcomeRetry, err
	}

	// Fetch message from IMAP
	msg, err := p.imapClient.FetchMessage(uid)
	if err != nil {
		return netflix.OutcomeRetry, err
	}

	// Parse email to normalized structure. A malformed message stays malformed.
	email, err := mailparse.Parse(msg)
	if err != nil {
		return netflix.OutcomeIgnored, fmt.Errorf("parse email: %w", err)
	}

	locallog := logging.Log.WithField("trace_id", email.TraceID)

	// Validate email age (15 minutes window)
	if !p.isEmailValid(email) {
		locallog.Infof("Message UID %d is older than %v (date: %v), skipping", uid, EmailValidityWindow, email.InternalDate)
		return netflix.OutcomeIgnored, nil
	}

	if err := ctx.Err(); err != nil {
		return netflix.OutcomeRetry, err
	}

	// Handle email with Netflix service (filters, browser automation)
	outcome := p.netflixService.HandleEmail(ctx, email)

	// Mark as seen only if successfully handled
	if outcome == netflix.OutcomeHandled {
		if err := p.imapClient.MarkSeen(uid); err != nil {
			locallog.Errorf("Error marking message UID %d as seen: %v", uid, err)
		}
	}

	// A shutdown in the middle of the browser work is not a failed attempt.
	return outcome, ctx.Err()
}

// isEmailValid checks if email is within the validity window (15 minutes)
func (p *Processor) isEmailValid(email *models.Email) bool {
	return p.isEmailValidAt(email, time.Now())
}

// isEmailValidAt allows testing with a fixed "now" time for deterministic unit tests
func (p *Processor) isEmailValidAt(email *models.Email, now time.Time) bool {
	if email.InternalDate.IsZero() {
		return true
	}

	cutoff := now.Add(-EmailValidityWindow)
	return !email.InternalDate.Before(cutoff) // inclusif
}
