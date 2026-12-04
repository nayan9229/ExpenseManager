package connectionstore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// blobPathname is the one object the stored Google Connection lives at.
// Production and Preview share the store, so they share this object
// (docs/adr/0004).
const blobPathname = "google-connection.json"

// blob is the Blob Connection Store: the stored Google Connection as one
// object in the private Vercel Blob store Production and Preview share. The
// calls are the ones ticket 01 proved from the Go runtime on a Preview
// deployment (its `## Answer`); the write is not a documented API.
//
// It holds no credential. Each call presents the one its context carries
// (CredentialFrom): the function's short-lived Vercel OIDC token, which is
// only handed over on the request it arrived with.
type blob struct {
	// storeID is BLOB_STORE_ID without its `store_` prefix.
	storeID string
	// pathname is blobPathname everywhere but in a check that must not
	// touch the Household's object.
	pathname string
	http     *http.Client
	// readTimeout and writeTimeout are how long one call may take.
	readTimeout, writeTimeout time.Duration
}

// Ticket 01 timed the calls from the function's region (bom1): a fresh read
// took 22 to 85 ms, a write 0.6 to 1.2 s because the write API is served
// from the United States. A read that has not answered in a few seconds is
// not going to, and the resolver has the environment variable to fall back
// on; a write is given several times its slowest sample, since giving up
// too early fails a Reconnect the Admin would have to repeat.
const (
	blobReadTimeout  = 3 * time.Second
	blobWriteTimeout = 10 * time.Second
)

// newBlob returns the adapter for the store Vercel names storeID
// (BLOB_STORE_ID: `store_` followed by the identifier in mixed case).
func newBlob(storeID string) *blob {
	return &blob{
		storeID:      strings.TrimPrefix(storeID, "store_"),
		pathname:     blobPathname,
		http:         &http.Client{},
		readTimeout:  blobReadTimeout,
		writeTimeout: blobWriteTimeout,
	}
}

// Load implements Store. It is a fresh read like LoadFresh: Vercel's cached
// read lagged an overwrite by over a minute in ticket 01, and the object is
// read once per cold start, so the cache would save nothing worth a stale
// Google Connection.
func (b *blob) Load(ctx context.Context) (Connection, bool, error) { return b.read(ctx) }

// LoadFresh implements Store.
func (b *blob) LoadFresh(ctx context.Context) (Connection, bool, error) { return b.read(ctx) }

// read is one GET of the object. 404 is the absent answer; any other
// status that is not 200 means the store could not be read (ticket 01: a
// credential Vercel does not accept is 403, distinct from 404).
func (b *blob) read(ctx context.Context) (Connection, bool, error) {
	status, object, err := b.send(ctx, b.readTimeout, http.MethodGet, b.readURL(), nil, nil)
	if err != nil {
		return Connection{}, false, fmt.Errorf("connectionstore: read the Blob store: %w", err)
	}
	switch status {
	case http.StatusOK:
		var conn Connection
		// The decoder's own error can quote the bytes it choked on, and
		// those bytes may be a refresh token: it is not passed on.
		if err := json.Unmarshal(object, &conn); err != nil || strings.TrimSpace(conn.RefreshToken) == "" {
			return Connection{}, false, errors.New("connectionstore: the object in the Blob store is not a stored Google Connection")
		}
		return conn, true, nil
	case http.StatusNotFound:
		return Connection{}, false, nil
	default:
		return Connection{}, false, fmt.Errorf("connectionstore: the Blob store answered %d to the read", status)
	}
}

// Save implements Store: one PUT that replaces the object. Vercel answers
// 200 once it is stored; anything else leaves the previous object in place.
func (b *blob) Save(ctx context.Context, conn Connection) error {
	object, err := json.Marshal(conn)
	if err != nil {
		return errors.New("connectionstore: the Google Connection cannot be written as JSON")
	}
	status, _, err := b.send(ctx, b.writeTimeout, http.MethodPut, b.writeURL(), object, map[string]string{
		// Leaving out any of these four is a refusal (ticket 01). Without
		// `x-allow-overwrite` a second Reconnect would be refused.
		"x-api-version":          "13",
		"x-vercel-blob-store-id": b.storeID,
		"x-vercel-blob-access":   "private",
		"x-allow-overwrite":      "1",
		// Optional. The cache lifetime otherwise defaults to a month; no
		// read here uses the cache, this bounds anything else that does.
		"x-content-type":          "application/json",
		"x-cache-control-max-age": "60",
	})
	if err != nil {
		return fmt.Errorf("connectionstore: write the Blob store: %w", err)
	}
	if status != http.StatusOK {
		return fmt.Errorf("connectionstore: the Blob store answered %d to the write", status)
	}
	return nil
}

// errNoCredential is a call whose context carried no credential.
var errNoCredential = errors.New("the request carried no credential for the Blob store")

// send makes one authenticated request, allowed timeout to finish, and
// returns the status and body. The body is for decoding only: Vercel's
// error bodies never go into an error or a log, in case one echoes what it
// was sent.
func (b *blob) send(ctx context.Context, timeout time.Duration, method, address string, body []byte, headers map[string]string) (int, []byte, error) {
	credential := credentialFor(ctx)
	if credential == "" {
		return 0, nil, errNoCredential
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+credential)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := b.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxBlobAnswer))
	if err != nil {
		return 0, nil, err
	}
	return res.StatusCode, answer, nil
}

// maxBlobAnswer bounds what is read of an answer. The object is three short
// fields; nothing Vercel sends back here comes near this.
const maxBlobAnswer = 64 << 10

// credentialFor is the credential for this one call: the one the request
// brought (ticket 01: the `x-vercel-oidc-token` header is the only place
// the Go runtime is given it), else VERCEL_OIDC_TOKEN, where Vercel
// documents it and where ticket 01 found it empty. Read on every call and
// never kept, so a renewed token is picked up as soon as Vercel sends one.
func credentialFor(ctx context.Context) string {
	if credential := strings.TrimSpace(CredentialFrom(ctx)); credential != "" {
		return credential
	}
	return strings.TrimSpace(os.Getenv("VERCEL_OIDC_TOKEN"))
}

// writeURL is where the object is written. The write API is one host for
// every store (the store is named in a header) and takes the pathname,
// escaped, in the query; the slash before `?` is part of it (ticket 01).
func (b *blob) writeURL() string {
	return "https://vercel.com/api/blob/?pathname=" + url.QueryEscape(b.pathname)
}

// readURL is where the object is read: the store's own host, which is the
// identifier in lower case, with the pathname as the path and `cache=0` so
// Vercel's CDN is bypassed (ticket 01).
func (b *blob) readURL() string {
	return "https://" + strings.ToLower(b.storeID) + ".private.blob.vercel-storage.com/" + b.pathname + "?cache=0"
}

// blobStore is the Production and Preview branch of FromEnv: the Blob
// Connection Store for the store identified by storeID (BLOB_STORE_ID, blank
// when the deployment has none), and whether there is one.
//
// There is one only where Vercel says this is Production or Preview
// (VERCEL_ENV, which Vercel sets on every deployment) and a store has been
// connected. That holds by itself, whatever the local-file branch decides:
// `vercel dev` (development), `go test` and any host that sets nothing never
// reach the Household's store, even with its identifier pulled into .env.
func blobStore(storeID string) (Store, bool) {
	if storeID == "" {
		return nil, false
	}
	switch strings.TrimSpace(os.Getenv("VERCEL_ENV")) {
	case "production", "preview":
		return newBlob(storeID), true
	default:
		return nil, false
	}
}
