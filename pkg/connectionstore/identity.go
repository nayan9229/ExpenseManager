package connectionstore

import "context"

type identityKey struct{}

// carried holds the identity behind a pointer: a context prints the values
// it carries, and a pointer prints as an address, never as what it points to.
type carried struct{ identity string }

// WithIdentity returns ctx carrying identity: the function's own
// short-lived proof of identity for this one request, which an adapter that
// has to authenticate (Blob) presents to its store. It travels in the
// context because it is only valid for the request it arrived on; never
// store it, log it or put it in an error.
func WithIdentity(ctx context.Context, identity string) context.Context {
	return context.WithValue(ctx, identityKey{}, &carried{identity})
}

// IdentityFrom returns the identity WithIdentity put in ctx, or "" when
// there is none (local development, tests, a request that carried none).
func IdentityFrom(ctx context.Context) string {
	if c, ok := ctx.Value(identityKey{}).(*carried); ok {
		return c.identity
	}
	return ""
}
