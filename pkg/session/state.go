package session

import (
	"crypto/hmac"
	"encoding/json"
	"strings"
	"time"
)

// statePrefix opens the signing input of every state. A Session's signing
// input opens with its base64url JWT header, which can never contain a
// colon, so no signature made for one is ever valid for the other.
const statePrefix = "state:"

// statePayload is what a state carries: what it is for and when it dies.
type statePayload struct {
	Purpose   string `json:"purpose"`
	ExpiresAt int64  `json:"exp"`
}

// SignState mints a state: a short-lived token, signed with the Session
// secret, that proves this server started one named thing (purpose) and
// nothing else. The `google-connection` function hands one to Google as the
// OAuth `state` and trusts it alone when Google sends the browser back,
// because that browser may not hold the Session cookie.
//
// A state is deliberately not a Session: it has two parts where a Session
// has three and its signature covers statePrefix, so Verify rejects every
// state and VerifyState rejects every Session.
func SignState(secret []byte, purpose string, expiresAt time.Time) string {
	payload, err := json.Marshal(statePayload{Purpose: purpose, ExpiresAt: expiresAt.Unix()})
	if err != nil {
		panic("session: a state payload always serialises: " + err.Error())
	}
	body := b64.EncodeToString(payload)
	return body + "." + b64.EncodeToString(mac(secret, statePrefix+body))
}

// VerifyState checks that state was minted by SignState with secret for
// purpose and has not expired at now. It returns ErrInvalid or ErrExpired.
func VerifyState(secret []byte, purpose, state string, now time.Time) error {
	body, signature, ok := strings.Cut(state, ".")
	if !ok {
		return ErrInvalid
	}
	given, err := b64.DecodeString(signature)
	if err != nil || !hmac.Equal(given, mac(secret, statePrefix+body)) {
		return ErrInvalid
	}
	raw, err := b64.DecodeString(body)
	if err != nil {
		return ErrInvalid
	}
	var payload statePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ErrInvalid
	}
	if payload.Purpose != purpose {
		return ErrInvalid
	}
	if payload.ExpiresAt == 0 || !now.Before(time.Unix(payload.ExpiresAt, 0)) {
		return ErrExpired
	}
	return nil
}
