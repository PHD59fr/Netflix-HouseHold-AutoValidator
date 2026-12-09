package health

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beat")
	if err := Check(path, time.Now()); err == nil {
		t.Error("missing heartbeat accepted")
	}
	if err := Beat(path); err != nil {
		t.Fatal(err)
	}
	if err := Check(path, time.Now()); err != nil {
		t.Errorf("fresh heartbeat rejected: %v", err)
	}
	if err := Check(path, time.Now().Add(2*MaxAge)); err == nil {
		t.Error("stale heartbeat accepted")
	}
}
