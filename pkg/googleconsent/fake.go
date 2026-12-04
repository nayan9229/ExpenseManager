package googleconsent

import (
	"context"
	"net/url"
	"sync"
)

// FakeConsentScreen is where Fake's consent address points.
const FakeConsentScreen = "https://consent.google.test/screen"

// Fake is an in-memory Consent for handler tests. Exported fields are for
// setup and assertions; the methods are the seam under test.
type Fake struct {
	mu sync.Mutex
	// Email is the account ConnectedAs names; Err, when set, is what it
	// returns instead (googleclient.ErrDisconnected for a dead Google
	// Connection).
	Email string
	Err   error
	// Grant is what Exchange answers; ExchangeErr, when set, is what it
	// returns instead, with no Grant.
	Grant       Grant
	ExchangeErr error
	// Exchanges records every call to Exchange, in order.
	Exchanges []Exchange
}

// Exchange is one call to Fake.Exchange.
type Exchange struct {
	ReturnAddress, Code, FolderID string
}

// NewFake returns a Consent whose Google has granted nothing and names no
// account.
func NewFake() *Fake { return &Fake{} }

// Address implements Consent: FakeConsentScreen carrying the return address
// as `redirect_uri` and the state as `state`, as Google's does.
func (f *Fake) Address(returnAddress, state string) string {
	return FakeConsentScreen + "?" + url.Values{"redirect_uri": {returnAddress}, "state": {state}}.Encode()
}

// Exchange implements Consent.
func (f *Fake) Exchange(_ context.Context, returnAddress, code, folderID string) (Grant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Exchanges = append(f.Exchanges, Exchange{ReturnAddress: returnAddress, Code: code, FolderID: folderID})
	if f.ExchangeErr != nil {
		return Grant{}, f.ExchangeErr
	}
	return f.Grant, nil
}

// ConnectedAs implements Consent.
func (f *Fake) ConnectedAs(context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return "", f.Err
	}
	return f.Email, nil
}

var _ Consent = (*Fake)(nil)
