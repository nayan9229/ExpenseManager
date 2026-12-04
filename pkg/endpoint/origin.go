package endpoint

import "net/http"

// Origin is the scheme and host the browser used to reach this function,
// for building an address that leads back to the app: the pairing link, and
// the return address Google is given for a Reconnect.
//
// The scheme is https unless a proxy says the app was reached over plain
// http (`vercel dev` on localhost). The host is the one a proxy forwarded,
// else the request's own.
func Origin(r *http.Request) (scheme, host string) {
	scheme = "https"
	if r.Header.Get("X-Forwarded-Proto") == "http" {
		scheme = "http"
	}
	host = r.Host
	if forwarded := r.Header.Get("X-Forwarded-Host"); forwarded != "" {
		host = forwarded
	}
	return scheme, host
}
