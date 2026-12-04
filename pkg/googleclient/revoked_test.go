package googleclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"
)

// The Admin removes the app's access in their Google account while a
// function instance is warm and still holds an access token for it. Google's
// APIs answer `401` to that token until it expires, up to an hour later, and
// the token endpoint is never asked in that time. The Household must hear
// "disconnected" at once, so Admin Mode offers Reconnect, and not a raw
// Google error for an hour.
func TestAGrantRevokedWhileAnInstanceIsWarmReachesEveryCallerAsTheDisconnectedError(t *testing.T) {
	for _, name := range []string{"Drive", "Sheets", "raw HTTP"} {
		t.Run(name, func(t *testing.T) {
			google := newFakeGoogle(t)
			svc := google.services(t, "1//0about-to-be-revoked")
			call := callers(google, svc)[name]
			if err := call(); err != nil {
				t.Fatalf("before the grant is revoked: %v", err)
			}
			google.revokes("1//0about-to-be-revoked")

			err := call()

			if !errors.Is(err, ErrDisconnected) {
				t.Fatalf("err = %v, want ErrDisconnected", err)
			}
			if got := google.presented(); !slices.Equal(got, []string{"1//0about-to-be-revoked", "1//0about-to-be-revoked"}) {
				t.Errorf("refresh tokens presented to Google = %q, want it asked again after the 401", got)
			}

			// The instance has let go of the access token Google refused: the
			// next request is told "disconnected" without offering it again.
			if err := call(); !errors.Is(err, ErrDisconnected) {
				t.Errorf("the next request: err = %v, want ErrDisconnected", err)
			}
			if got := len(google.authorizations()); got != 2 {
				t.Errorf("Google's APIs were called %d times, want the warm-up and the one refused call", got)
			}
		})
	}
}

// The same on a deployment whose stored Google Connection is the one the
// Admin revoked: a revocation at Google takes the environment variable's
// grant with it, so every candidate is dead.
func TestARevokedStoredGoogleConnectionOnAWarmInstanceIsTheDisconnectedError(t *testing.T) {
	google := newFakeGoogle(t)
	store := holding(t, fromAReconnect)
	svc, err := NewServices(context.Background(), google.request(context.Background(), fromTheEnvironment, store))
	if err != nil {
		t.Fatal(err)
	}
	svc.Drive.BasePath = google.URL + "/drive/v3/"
	if _, err := svc.Drive.Files.Get("folder-123").Do(); err != nil {
		t.Fatalf("before the grant is revoked: %v", err)
	}
	google.passes(time.Minute)
	google.revokes(fromAReconnect, fromTheEnvironment)

	_, err = svc.Drive.Files.Get("folder-123").Do()

	if !errors.Is(err, ErrDisconnected) {
		t.Fatalf("err = %v, want ErrDisconnected", err)
	}
	if store.Loads != 2 {
		t.Errorf("the store was read %d times, want the cold start's read and one look for a Reconnect", store.Loads)
	}
}

// A `401` does not always mean the grant is gone. When Google issues a new
// access token, the answer the caller gets is the `401` itself, untouched:
// the request is not sent again, because an upload's body cannot be.
func TestA401WhileTheGoogleConnectionIsAliveIsReturnedAsItWasAndNotReplayed(t *testing.T) {
	google := newFakeGoogle(t)
	svc := google.services(t, "1//0healthy")
	if _, err := svc.Drive.Files.Get("folder-123").Do(); err != nil {
		t.Fatal(err)
	}
	google.replaces("ya29.second")

	res, err := svc.HTTP.Post(google.URL+"/upload/drive/v3/files", "image/jpeg", http.NoBody)

	if err != nil {
		t.Fatalf("err = %v, want Google's 401 as the answer", err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || string(body) != invalidCredentials {
		t.Errorf("answer = %d %s, want Google's 401 and its body", res.StatusCode, body)
	}
	if got := google.authorizations(); !slices.Equal(got, []string{"Bearer ya29.fresh", "Bearer ya29.fresh"}) {
		t.Errorf("Google's APIs saw %q, want the upload sent once, with the access token the instance held", got)
	}

	// The instance now holds the new access token, so the next call works.
	if _, err := svc.Drive.Files.Get("folder-123").Do(); err != nil {
		t.Errorf("the next call: %v, want it served with the new access token", err)
	}
	if got := google.authorizations(); len(got) != 3 || got[2] != "Bearer ya29.second" {
		t.Errorf("Google's APIs saw %q, want the next call made with the new access token", got)
	}
	if got := google.presented(); !slices.Equal(got, []string{"1//0healthy", "1//0healthy"}) {
		t.Errorf("refresh tokens presented to Google = %q, want one new access token asked for", got)
	}
}

// Only a `401` says the access token was refused. Any other failure from
// Google's APIs is passed on with no question to the token endpoint.
func TestOtherFailuresFromGooglesAPIsDoNotAskForANewAccessToken(t *testing.T) {
	google := newFakeGoogle(t)
	svc := google.services(t, "1//0healthy")

	res, err := svc.HTTP.Get(google.URL + "/drive/v3/quota-exceeded")

	if err != nil || res.StatusCode != http.StatusForbidden {
		t.Fatalf("answer = %v, %v; want Google's 403", res, err)
	}
	res.Body.Close()
	if got := google.presented(); !slices.Equal(got, []string{"1//0healthy"}) {
		t.Errorf("refresh tokens presented to Google = %q, want only the first access token asked for", got)
	}
}
