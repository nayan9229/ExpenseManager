package connectionstore

import "context"

type credentialKey struct{}

// carried holds the credential behind a pointer: a context prints the values
// it carries, and a pointer prints as an address, never as what it points to.
type carried struct{ credential string }

// WithCredential returns ctx carrying credential: the function's own
// short-lived proof of identity for this one request, which an adapter that
// has to authenticate (Blob) presents to its store. It travels in the
// context because it is only valid for the request it arrived on; never
// store it, log it or put it in an error.
func WithCredential(ctx context.Context, credential string) context.Context {
	return context.WithValue(ctx, credentialKey{}, &carried{credential})
}

// CredentialFrom returns the credential WithCredential put in ctx, or ""
// when there is none (local development, tests, a request that carried
// none).
func CredentialFrom(ctx context.Context) string {
	if c, ok := ctx.Value(credentialKey{}).(*carried); ok {
		return c.credential
	}
	return ""
}
