package googleclient

import (
	"errors"
	"net/http"
	"strings"

	"golang.org/x/oauth2"
)

// Client returns the HTTP client that reaches Google's APIs as the resolved
// Google Connection: every request carries an access token from r.
//
// It also notices a grant that was revoked at Google while the instance
// still held an access token for it. Google's APIs answer `401` to such a
// token until it expires, up to an hour later, and the token endpoint, the
// only place a dead Google Connection is recognised, is not asked in that
// time. So a `401` makes the instance let go of the access token it sent and
// ask r for a new one:
//
//   - r says the Google Connection is disconnected: the request fails with
//     that error (errors.Is(err, ErrDisconnected)), as it would have had the
//     instance been cold.
//   - Anything else: the `401` is returned as Google sent it. The request is
//     not sent again, because an upload's body cannot be; the caller's next
//     request gets the new access token.
func (r *Resolver) Client() *http.Client {
	return &http.Client{Transport: &oauth2.Transport{Source: r, Base: checkingRefusals{r}}}
}

// checkingRefusals is the transport beneath the one that adds the access
// token, so it sees the token each request was sent with.
type checkingRefusals struct{ resolver *Resolver }

// RoundTrip implements http.RoundTripper.
func (c checkingRefusals) RoundTrip(req *http.Request) (*http.Response, error) {
	// Looked up on every request, not kept: the default transport is what
	// tests replace to stand in for Google.
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil || res.StatusCode != http.StatusUnauthorized {
		return res, err
	}
	if _, accessToken, ok := strings.Cut(req.Header.Get("Authorization"), " "); ok {
		discard(accessToken)
	}
	if _, err := c.resolver.Token(); errors.Is(err, ErrDisconnected) {
		res.Body.Close()
		return nil, err
	}
	return res, nil
}
