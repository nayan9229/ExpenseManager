package googleclient_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
)

// driveAnswering stands in for Drive: every call gets status and body.
func driveAnswering(t *testing.T, status int, body string) *drive.Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	svc, err := drive.NewService(context.Background(), option.WithEndpoint(srv.URL), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// googleError is Drive's error body (handle-errors guide) with one reason.
func googleError(code int, reason, message string) string {
	return `{"error":{"code":` + strconv.Itoa(code) + `,"message":"` + message + `","errors":[{"domain":"global","reason":"` + reason + `","message":"` + message + `"}]}}`
}

// The Google answers that mean "this folder cannot be reached" (and the
// ones that do not), for the three Drive calls made about a Book's folder.
var answers = []struct {
	name        string
	status      int
	body        string
	unreachable bool
}{
	{"404 notFound: the ID does not exist or the account cannot see it", 404, googleError(404, "notFound", "File not found: folder-x."), true},
	{"403 insufficientFilePermissions: shared read-only", 403, googleError(403, "insufficientFilePermissions", "The user does not have sufficient permissions for file folder-x."), true},
	{"403 userRateLimitExceeded", 403, googleError(403, "userRateLimitExceeded", "User Rate Limit Exceeded"), false},
	{"403 storageQuotaExceeded", 403, googleError(403, "storageQuotaExceeded", "The user's Drive storage quota has been exceeded."), false},
	{"403 insufficientPermissions: a scope is missing", 403, googleError(403, "insufficientPermissions", "Insufficient Permission"), false},
	{"401 authError", 401, googleError(401, "authError", "Invalid Credentials"), false},
	{"500 backendError", 500, googleError(500, "backendError", "Backend Error"), false},
}

func TestSearchingOrCreatingInAFolderTellsAFolderOutOfReachApart(t *testing.T) {
	for _, a := range answers {
		t.Run(a.name, func(t *testing.T) {
			svc := driveAnswering(t, a.status, a.body)

			_, findErr := googleclient.FindChild(context.Background(), svc, "folder-x", "Expenses_Database", googleclient.SpreadsheetMIME)
			_, createErr := googleclient.CreateChild(context.Background(), svc, "folder-x", "Receipts", googleclient.FolderMIME)

			for call, err := range map[string]error{"FindChild": findErr, "CreateChild": createErr} {
				if err == nil {
					t.Fatalf("%s succeeded on a %d", call, a.status)
				}
				if got := errors.Is(err, googleclient.ErrFolderUnreachable); got != a.unreachable {
					t.Errorf("%s: folder out of reach = %v, want %v (err %v)", call, got, a.unreachable, err)
				}
				if strings.Contains(err.Error(), "cannot be reached") {
					t.Errorf("%s: the message changed: %q; it must stay Google's, as before", call, err)
				}
			}
		})
	}
}

func TestAskingAboutAFolderSaysWhetherItCanBeReached(t *testing.T) {
	for _, c := range []struct {
		name        string
		status      int
		body        string
		unreachable bool
		ok          bool
	}{
		{"a folder", 200, `{"id":"folder-x","mimeType":"application/vnd.google-apps.folder","trashed":false}`, false, true},
		{"a folder in the trash", 200, `{"id":"folder-x","mimeType":"application/vnd.google-apps.folder","trashed":true}`, true, false},
		{"a file, not a folder", 200, `{"id":"folder-x","mimeType":"application/vnd.google-apps.spreadsheet"}`, true, false},
		{"not found", 404, googleError(404, "notFound", "File not found: folder-x."), true, false},
		{"Google failing", 500, googleError(500, "backendError", "Backend Error"), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := googleclient.CheckFolder(context.Background(), driveAnswering(t, c.status, c.body), "folder-x")

			if (err == nil) != c.ok {
				t.Fatalf("CheckFolder = %v, want ok = %v", err, c.ok)
			}
			if got := errors.Is(err, googleclient.ErrFolderUnreachable); got != c.unreachable {
				t.Errorf("folder out of reach = %v, want %v (err %v)", got, c.unreachable, err)
			}
		})
	}
}

// A dead Google Connection reaches a call as a transport failure, never as
// Drive's answer about a folder.
func TestADeadGoogleConnectionIsNotAFolderOutOfReach(t *testing.T) {
	svc, err := drive.NewService(context.Background(), option.WithHTTPClient(&http.Client{Transport: deadTransport{}}))
	if err != nil {
		t.Fatal(err)
	}

	_, findErr := googleclient.FindChild(context.Background(), svc, "folder-x", "Receipts", googleclient.FolderMIME)
	checkErr := googleclient.CheckFolder(context.Background(), svc, "folder-x")

	for _, err := range []error{findErr, checkErr} {
		if !errors.Is(err, googleclient.ErrDisconnected) || errors.Is(err, googleclient.ErrFolderUnreachable) {
			t.Errorf("err = %v, want the dead Google Connection and not a folder out of reach", err)
		}
	}
}

type deadTransport struct{}

func (deadTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, googleclient.ErrDisconnected
}
