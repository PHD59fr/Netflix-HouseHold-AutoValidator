package models

import "time"

// Email represents a normalized parsed email message
type Email struct {
	UID       uint32
	From      string
	To        []string
	ToPrimary string
	Subject   string
	BodyText  string
	BodyHTML  string
	// AuthResults holds the Authentication-Results headers, topmost first.
	AuthResults  []string
	InternalDate time.Time
	TraceID      string
}
