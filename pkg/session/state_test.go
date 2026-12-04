package session_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/session"
)

const reconnect = "google-reconnect"

func TestASignedStateVerifiesForItsPurposeUntilItExpires(t *testing.T) {
	state := session.SignState(secret, reconnect, issuedAt.Add(10*time.Minute))

	if err := session.VerifyState(secret, reconnect, state, issuedAt.Add(9*time.Minute)); err != nil {
		t.Fatalf("VerifyState one minute before the expiry: %v", err)
	}
}

func TestAStateMintedForAnotherPurposeIsRejected(t *testing.T) {
	state := session.SignState(secret, "something-else", issuedAt.Add(10*time.Minute))

	if err := session.VerifyState(secret, reconnect, state, issuedAt); !errors.Is(err, session.ErrInvalid) {
		t.Fatalf("VerifyState for another purpose: err = %v, want ErrInvalid", err)
	}
}

func TestAForgedStateIsRejected(t *testing.T) {
	state := session.SignState(secret, reconnect, issuedAt.Add(10*time.Minute))
	body, signature, _ := strings.Cut(state, ".")
	// The payload an attacker wants: the same purpose, alive for ten years.
	longLived, _ := json.Marshal(map[string]any{"purpose": reconnect, "exp": issuedAt.Add(10 * 365 * 24 * time.Hour).Unix()})

	forgeries := map[string]string{
		"signed with another secret": session.SignState([]byte("the-previous-secret-before-rotation"), reconnect, issuedAt.Add(10*time.Minute)),
		"payload swapped":            base64.RawURLEncoding.EncodeToString(longLived) + "." + signature,
		"signature tampered":         tampered(state),
		"signature dropped":          body + ".",
		"no signature part":          body,
		"empty":                      "",
		"garbage":                    "not a state",
		"extra part":                 state + ".extra",
	}
	for name, forged := range forgeries {
		if err := session.VerifyState(secret, reconnect, forged, issuedAt); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

// The two directions below are what keeps a paired device's Session from
// being replayed as Google's `state`, and a `state` (which travels through
// Google and the address bar) from being used as a Session.
func TestASessionIsNeverAcceptedAsAState(t *testing.T) {
	token, err := session.Sign(secret, session.Claims{DeviceID: "dev-123", IssuedAt: issuedAt.Unix(), ExpiresAt: expiresAt.Unix()})
	if err != nil {
		t.Fatal(err)
	}
	header, rest, _ := strings.Cut(token, ".")
	payload, signature, _ := strings.Cut(rest, ".")

	attempts := map[string]string{
		"the Session as it is":                      token,
		"its payload and signature":                 payload + "." + signature,
		"its header and payload as the signed part": header + "." + payload + "." + signature,
		"its header and signature":                  header + "." + signature,
	}
	for name, attempt := range attempts {
		if err := session.VerifyState(secret, reconnect, attempt, issuedAt.Add(time.Minute)); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestAStateIsNeverAcceptedAsASession(t *testing.T) {
	state := session.SignState(secret, reconnect, issuedAt.Add(10*time.Minute))
	body, signature, _ := strings.Cut(state, ".")
	// The one header Verify accepts, put in front by an attacker who knows it.
	sessionHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))

	attempts := map[string]string{
		"the state as it is":             state,
		"with a Session header in front": sessionHeader + "." + body + "." + signature,
		"with its body as the header":    body + "." + body + "." + signature,
	}
	for name, attempt := range attempts {
		if _, err := session.Verify(secret, attempt, issuedAt.Add(time.Minute)); !errors.Is(err, session.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

func TestAnExpiredStateIsRejected(t *testing.T) {
	expiry := issuedAt.Add(10 * time.Minute)
	state := session.SignState(secret, reconnect, expiry)

	for _, now := range []time.Time{expiry, expiry.Add(time.Second), expiry.Add(24 * time.Hour)} {
		if err := session.VerifyState(secret, reconnect, state, now); !errors.Is(err, session.ErrExpired) {
			t.Errorf("VerifyState %v after the expiry: err = %v, want ErrExpired", now.Sub(expiry), err)
		}
	}
}
