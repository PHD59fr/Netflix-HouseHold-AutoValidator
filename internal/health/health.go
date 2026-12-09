// Package health lets a container runtime detect a process that no longer
// watches the mailbox.
package health

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// MaxAge exceeds both the IDLE poll interval and the longest handling of one
// email.
const MaxAge = 15 * time.Minute

// DefaultPath is the heartbeat file shared with the -healthcheck run.
func DefaultPath() string {
	return filepath.Join(os.TempDir(), "netflix-validator.heartbeat")
}

// Beat records that the mailbox is being watched.
func Beat(path string) error {
	return os.WriteFile(path, []byte(time.Now().Format(time.RFC3339)), 0o600)
}

// Check fails when the last beat is missing or too old.
func Check(path string, now time.Time) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("no heartbeat: %w", err)
	}
	if age := now.Sub(info.ModTime()); age > MaxAge {
		return fmt.Errorf("last heartbeat %s ago", age.Round(time.Second))
	}
	return nil
}
