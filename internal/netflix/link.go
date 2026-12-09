package netflix

import (
	"net/url"
	"regexp"
	"strings"
)

// An optional locale prefix such as /fr or /fr-be is accepted.
var confirmationPath = regexp.MustCompile(`^(/[a-z]{2}(-[a-zA-Z]{2})?)?/account/update-primary-location/?$`)

// isNetflixURL reports whether u is an HTTPS URL served by Netflix itself,
// without embedded credentials or an unusual port.
func isNetflixURL(u *url.URL) bool {
	host := strings.ToLower(u.Hostname())
	return u.Scheme == "https" &&
		u.User == nil &&
		(host == "netflix.com" || host == "www.netflix.com") &&
		(u.Port() == "" || u.Port() == "443")
}

// isConfirmationLink reports whether a link found in an email may be opened.
func isConfirmationLink(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && isNetflixURL(u) && confirmationPath.MatchString(u.Path)
}

// trustedPageURL guards every action taken on a loaded page, so a redirect away
// from Netflix is never clicked. Tests replace it to use a local server.
var trustedPageURL = func(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && isNetflixURL(u)
}
