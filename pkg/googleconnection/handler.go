// Package googleconnection implements the `google-connection` function: the
// server side of Reconnect (GLOSSARY: Google Connection, Reconnect; spec
// "Reconnect the Google Connection from Admin Mode"; docs/adr/0004).
//
// One function slot serves three things, told apart by method and query:
//
//   - Status (GET, no query): whether the Household is connected, as which
//     Google account, and whether a Reconnect can be started here.
//   - Start (POST): the address of Google's consent screen.
//   - Return (GET carrying Google's `code` or `error`, and `state`): Google
//     sending the browser back.
//
// Status and Start need a Session like every guarded function. The role is
// not checked (ADR-0002): the one server-side gate is that the Google
// account granting access must own the Household's Drive folder.
package googleconnection

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/deps"
	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/googleconsent"
	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/httpjson"
	"github.com/nayan9229/ExpenseManager/pkg/session"
)

// Service is the function wired to its seams.
type Service struct {
	Consent googleconsent.Consent
	// Connections is the deployment's Connection Store; a Reconnect saves
	// the new Google Connection to it.
	Connections connectionstore.Choice
	// FolderID is the Household's Drive folder (GOOGLE_DRIVE_FOLDER_ID).
	FolderID string
	// Preview is true on a Vercel Preview deployment, where Google would
	// refuse the return address and so no Reconnect is offered.
	Preview bool
	// Reconnected, when set, is called with the new Google Connection once
	// a Reconnect has saved it to the Connection Store, and never for one
	// that was not saved. Production wires it to the connection resolver,
	// so the function instance that saved it uses it at once.
	Reconnected func(connectionstore.Connection)
}

// Status is the answer to a Status request.
type Status struct {
	Connected bool `json:"connected"`
	// Email names the connected Google account; null when disconnected.
	Email        *string `json:"email"`
	CanReconnect bool    `json:"canReconnect"`
}

// Started is the answer to a Start request: the address of Google's consent
// screen, for the browser to navigate its whole window to.
type Started struct {
	URL string `json:"url"`
}

// StatePurpose is the purpose the OAuth `state` is signed for: the marker
// that keeps a state minted for anything else from standing in for one
// minted by Start. (That a `state` is never a Session, nor a Session a
// `state`, is session.SignState's doing.)
const StatePurpose = "google-reconnect"

// stateLifetime is how long the Admin has to get through Google's screens.
const stateLifetime = 10 * time.Minute

// path is where the function is served, and so where Google returns to.
const path = "/api/google-connection"

// function is the `google-connection` function's name and methods.
var function = endpoint.Function{Name: "google-connection", Methods: []string{http.MethodGet, http.MethodPost}}

// Handler serves the function with s as its seams: the entry tests use.
func (s Service) Handler() http.HandlerFunc {
	return serve(func(*http.Request) (Service, error) { return s, nil })
}

// Handler is the production entry `api/` calls: the seams come from the
// environment.
func Handler(w http.ResponseWriter, r *http.Request) {
	serve(fromEnv)(w, r)
}

// fromEnv builds the production seams for one request. r must already carry
// the store's credential (endpoint.WithStoreCredential): deps.FromEnv hands
// its context to the connection resolver.
func fromEnv(r *http.Request) (Service, error) {
	cfg, err := googleclient.ConfigFromEnv()
	if err != nil {
		return Service{}, err
	}
	d, err := deps.FromEnv(r.Context())
	if err != nil {
		return Service{}, err
	}
	return Service{
		Consent:     googleconsent.New(cfg, d.Resolver.Client()),
		Connections: d.Connections,
		FolderID:    d.FolderID,
		// Vercel sets VERCEL_ENV on every deployment; anything but a Preview
		// (Production, or localhost) may Reconnect. On localhost the
		// variable is whatever the developer's .env holds, `preview`
		// included once a deployment's variables have been pulled, so the
		// local file having been chosen is what says "not a deployment".
		Preview:     os.Getenv("VERCEL_ENV") == "preview" && d.Connections.Kind != connectionstore.LocalFile,
		Reconnected: d.Resolver.Reconnected,
	}, nil
}

// serve is the function's routing, shared by the test entry and the
// production one; build makes the seams for one request.
//
// endpoint.Function.Production cannot wrap it whole, because that demands a
// Session of every request and Return has none. So the same steps are taken
// here in the same spirit: the method first, so a wrong one is a 405 before
// anything is read; the store's credential into the context for all three
// routes; then a Session for Status and Start, and the signed `state` for
// Return, each before build reads the environment.
func serve(build func(*http.Request) (Service, error)) http.HandlerFunc {
	guarded := func(work func(Service, http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return session.Require(func(w http.ResponseWriter, r *http.Request) {
			s, err := build(r)
			if err != nil {
				httpjson.WriteError(w, http.StatusInternalServerError, "SERVER_MISCONFIGURED", err.Error())
				return
			}
			work(s, w, r)
		})
	}
	start, status := guarded(Service.start), guarded(Service.status)
	return func(w http.ResponseWriter, r *http.Request) {
		if function.RejectMethod(w, r) {
			return
		}
		r = endpoint.WithStoreCredential(r)
		switch {
		case r.Method == http.MethodPost:
			start(w, r)
		case isReturn(r):
			comeBack(build, w, r)
		default:
			status(w, r)
		}
	}
}

// returnAddress is this function on the origin the browser used: the
// address Google sends the browser back to. Google refuses one that is not
// registered on the OAuth client, which is what confines a Reconnect to
// Production and localhost.
func returnAddress(r *http.Request) string {
	scheme, host := endpoint.Origin(r)
	return (&url.URL{Scheme: scheme, Host: host, Path: path}).String()
}

// start answers Start: it mints the `state` and hands out the consent
// address that carries it.
func (s Service) start(w http.ResponseWriter, r *http.Request) {
	if !s.canReconnect() {
		httpjson.WriteError(w, http.StatusConflict, "RECONNECT_UNAVAILABLE", "Reconnect Google is not available on this deployment")
		return
	}
	secret, err := session.SecretFromEnv()
	if err != nil {
		httpjson.WriteError(w, http.StatusInternalServerError, "SERVER_MISCONFIGURED", err.Error())
		return
	}
	state := session.SignState(secret, StatePurpose, time.Now().Add(stateLifetime))
	w.Header().Set("Cache-Control", "no-store")
	httpjson.Write(w, http.StatusOK, Started{URL: s.Consent.Address(returnAddress(r), state)})
}

// canReconnect reports whether a Reconnect can complete on this deployment:
// not on a Preview deployment (Google refuses its return address), and not
// where there is no Connection Store to save the new Google Connection to.
func (s Service) canReconnect() bool {
	return !s.Preview && s.Connections.Kind != connectionstore.None && s.Connections.Store != nil
}

// status answers Status. A dead Google Connection is an answer (200,
// `connected: false`), because finding that out is what the app asked for;
// any other Google failure goes through the shared mapping, so an outage is
// never shown as "disconnected".
func (s Service) status(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	answer := Status{CanReconnect: s.canReconnect()}
	email, err := s.Consent.ConnectedAs(r.Context())
	switch {
	case err == nil:
		answer.Connected, answer.Email = true, &email
	case errors.Is(err, googleclient.ErrDisconnected):
	default:
		googleerror.Write(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, answer)
}
