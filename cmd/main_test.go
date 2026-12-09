package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"netflix-household-validator/internal/health"
	"netflix-household-validator/internal/models"
	"netflix-household-validator/internal/netflix"

	"github.com/emersion/go-imap"
)

type batchClient struct {
	uids    []uint32
	fetched []uint32
}

func (c *batchClient) Connect(context.Context, string) error       { return nil }
func (c *batchClient) Login(context.Context, string, string) error { return nil }
func (c *batchClient) SelectMailbox(string) error                  { return nil }
func (c *batchClient) UIDValidity() uint32                         { return 1 }
func (c *batchClient) Close() error                                { return nil }
func (c *batchClient) WaitForNewMail(context.Context) error        { return nil }
func (c *batchClient) MarkSeen(uint32) error                       { return nil }

func (c *batchClient) ListUnseenUIDs(time.Duration, string) ([]uint32, error) {
	return c.uids, nil
}

func (c *batchClient) FetchMessage(uid uint32) (*imap.Message, error) {
	c.fetched = append(c.fetched, uid)
	// An empty message is rejected by the parser after the fetch. The test
	// exercises batching without involving browser automation.
	return &imap.Message{}, nil
}

func TestFetchAndProcessEmailsResumesAfterLimit(t *testing.T) {
	client := &batchClient{}
	for uid := uint32(1); uid <= maxEmailsPerCycle+1; uid++ {
		client.uids = append(client.uids, uid)
	}
	processed := make(map[uint32]struct{})
	attempts := make(map[uint32]int)
	run := func() (bool, error) {
		return fetchAndProcessEmails(context.Background(), client, nil, "", processed, attempts, func(bool) {})
	}

	more, err := run()
	if err != nil {
		t.Fatalf("first processing pass: %v", err)
	}
	if !more || len(client.fetched) != maxEmailsPerCycle {
		t.Fatalf("first pass: more=%t, fetched=%d; want true and %d", more, len(client.fetched), maxEmailsPerCycle)
	}
	if client.fetched[0] != maxEmailsPerCycle+1 {
		t.Fatalf("first fetched UID = %d, want the newest", client.fetched[0])
	}

	more, err = run()
	if err != nil {
		t.Fatalf("second processing pass: %v", err)
	}
	if more || len(client.fetched) != maxEmailsPerCycle+1 || client.fetched[len(client.fetched)-1] != 1 {
		t.Fatalf("second pass: more=%t, fetched=%v; want UID 1 handled last", more, client.fetched)
	}

	// A new cycle must not download ignored messages again.
	clear(processed)
	if _, err := run(); err != nil {
		t.Fatalf("third processing pass: %v", err)
	}
	if len(client.fetched) != maxEmailsPerCycle+1 {
		t.Fatalf("ignored messages were fetched again: %d fetches", len(client.fetched))
	}
}

func TestStableConnectionResetsFailureCount(t *testing.T) {
	defer imapFailureCount.Store(0)
	now := time.Now()

	imapFailureCount.Store(7)
	noteConnectionLost(now.Add(-time.Second), now)
	if got := imapFailureCount.Load(); got != 7 {
		t.Errorf("short connection: count = %d, want 7", got)
	}
	noteConnectionLost(now.Add(-3*time.Minute), now)
	if got := imapFailureCount.Load(); got != 0 {
		t.Errorf("stable connection: count = %d, want 0", got)
	}
	if got := backoffFor(50); got != maxBackoff {
		t.Errorf("backoffFor(50) = %s", got)
	}
}

// failingClient serves one recent, valid Netflix email.
type failingClient struct{ batchClient }

func (c *failingClient) FetchMessage(uint32) (*imap.Message, error) {
	return &imap.Message{
		InternalDate: time.Now(),
		Body: map[*imap.BodySectionName]imap.Literal{
			{}: bytes.NewBufferString("From: info@account.netflix.com\r\nSubject: s\r\n\r\n" +
				"https://www.netflix.com/account/update-primary-location?nftoken=a\r\n"),
		},
	}, nil
}

type failingBrowser struct{ opened int }

func (b *failingBrowser) OpenUpdatePrimaryLocation(context.Context, string, string) (models.BrowserResult, error) {
	b.opened++
	return models.ResultFailed, nil
}

func TestFailureIsReportedOnFirstCycleOnly(t *testing.T) {
	client := &failingClient{batchClient{uids: []uint32{1}}}
	browser := &failingBrowser{}
	service := netflix.NewService(browser, &models.Config{TargetFrom: "info@account.netflix.com", TargetSubject: "s"})
	attempts := make(map[uint32]int)
	var reports []bool

	for cycle := 0; cycle <= maxEmailAttempts; cycle++ {
		_, err := fetchAndProcessEmails(context.Background(), client, service, "", make(map[uint32]struct{}), attempts,
			func(firstFailure bool) { reports = append(reports, firstFailure) })
		if err != nil {
			t.Fatalf("cycle %d: %v", cycle, err)
		}
	}

	if browser.opened != maxEmailAttempts {
		t.Errorf("browser opened %d times, want %d", browser.opened, maxEmailAttempts)
	}
	if !slices.Equal(reports, []bool{true, false, false}) {
		t.Errorf("reports = %v, want a single alert on the first cycle", reports)
	}
}

// loopClient fails to connect a few times, then loses IDLE once.
type loopClient struct {
	batchClient
	connectFailures int
	connects, waits int
	stop            context.CancelFunc
}

func (c *loopClient) Connect(context.Context, string) error {
	c.connects++
	if c.connects <= c.connectFailures {
		return errors.New("refused")
	}
	return nil
}

func (c *loopClient) WaitForNewMail(context.Context) error {
	c.waits++
	if c.waits == 1 {
		return errors.New("IDLE dropped")
	}
	c.stop()
	return context.Canceled
}

func TestRunReconnectsAlertsAndBeats(t *testing.T) {
	defer imapFailureCount.Store(0)
	original := sleep
	var waited []time.Duration
	sleep = func(_ context.Context, d time.Duration) { waited = append(waited, d) }
	defer func() { sleep = original }()

	alerts := make(chan struct{}, 10)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		alerts <- struct{}{}
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &loopClient{connectFailures: alertAfterFailures, stop: cancel}
	heartbeat := filepath.Join(t.TempDir(), "beat")

	run(ctx, client, nil, &models.Config{AlertWebhook: server.URL}, heartbeat)

	if client.connects != alertAfterFailures+2 || client.waits != 2 {
		t.Errorf("connects = %d, waits = %d", client.connects, client.waits)
	}
	// The first failure retries at once, the later ones back off.
	if len(waited) != alertAfterFailures || waited[len(waited)-1] != maxBackoff {
		t.Errorf("waits between attempts: %v", waited)
	}
	if len(alerts) != 1 {
		t.Errorf("alerts = %d, want 1", len(alerts))
	}
	if err := health.Check(heartbeat, time.Now()); err != nil {
		t.Errorf("heartbeat: %v", err)
	}
}
