package emailprocessor

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"netflix-household-validator/internal/models"
	"netflix-household-validator/internal/netflix"

	"github.com/emersion/go-imap"
)

type fakeClient struct {
	msg      *imap.Message
	fetchErr error
	seen     []uint32
}

func (c *fakeClient) Connect(context.Context, string) error                  { return nil }
func (c *fakeClient) Login(context.Context, string, string) error            { return nil }
func (c *fakeClient) SelectMailbox(string) error                             { return nil }
func (c *fakeClient) UIDValidity() uint32                                    { return 1 }
func (c *fakeClient) ListUnseenUIDs(time.Duration, string) ([]uint32, error) { return nil, nil }
func (c *fakeClient) FetchMessage(uint32) (*imap.Message, error)             { return c.msg, c.fetchErr }
func (c *fakeClient) Close() error                                           { return nil }
func (c *fakeClient) WaitForNewMail(context.Context) error                   { return nil }
func (c *fakeClient) MarkSeen(uid uint32) error {
	c.seen = append(c.seen, uid)
	return nil
}

type fakeBrowser struct{ result models.BrowserResult }

func (b fakeBrowser) OpenUpdatePrimaryLocation(context.Context, string, string) (models.BrowserResult, error) {
	return b.result, nil
}

func message(date time.Time) *imap.Message {
	return &imap.Message{
		InternalDate: date,
		Body: map[*imap.BodySectionName]imap.Literal{
			{}: bytes.NewBufferString("From: info@account.netflix.com\r\nSubject: s\r\n\r\n" +
				"https://www.netflix.com/account/update-primary-location?nftoken=a\r\n"),
		},
	}
}

func TestProcessEmail(t *testing.T) {
	cfg := &models.Config{TargetFrom: "info@account.netflix.com", TargetSubject: "s"}
	fetchErr := errors.New("connection reset")

	tests := []struct {
		name     string
		client   fakeClient
		result   models.BrowserResult
		want     netflix.Outcome
		wantErr  bool
		wantSeen bool
	}{
		{"success is marked seen", fakeClient{msg: message(time.Now())}, models.ResultSuccess, netflix.OutcomeHandled, false, true},
		{"failure stays unseen", fakeClient{msg: message(time.Now())}, models.ResultFailed, netflix.OutcomeRetry, false, false},
		{"too old", fakeClient{msg: message(time.Now().Add(-time.Hour))}, models.ResultSuccess, netflix.OutcomeIgnored, false, false},
		{"fetch error", fakeClient{fetchErr: fetchErr}, models.ResultSuccess, netflix.OutcomeRetry, true, false},
		{"malformed", fakeClient{msg: &imap.Message{}}, models.ResultSuccess, netflix.OutcomeIgnored, true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := tt.client
			processor := NewProcessor(&client, netflix.NewService(fakeBrowser{tt.result}, cfg))
			got, err := processor.ProcessEmail(context.Background(), 7)
			if got != tt.want || (err != nil) != tt.wantErr || (len(client.seen) == 1) != tt.wantSeen {
				t.Errorf("outcome %v, err %v, seen %v", got, err, client.seen)
			}
		})
	}
}
