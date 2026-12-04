package connectionstore_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// localFile returns where a test keeps its local Connection Store file: in
// a directory of its own, which holds no such file yet.
func localFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), ".google-connection.local.json")
}

// same compares two stored Google Connections; the time is compared as an
// instant because it has been through its RFC 3339 form.
func same(a, b connectionstore.Connection) bool {
	return a.RefreshToken == b.RefreshToken && a.Email == b.Email && a.ReconnectedAt.Equal(b.ReconnectedAt)
}

// A developer who has not Reconnected on localhost, or who removed the file
// to go back to the environment variable, has nothing stored. That is not a
// failure.
func TestAMissingLocalFileIsNothingStored(t *testing.T) {
	var store connectionstore.Store = connectionstore.NewFile(localFile(t))

	if _, found, err := store.Load(context.Background()); err != nil || found {
		t.Errorf("Load: found = %v err = %v, want absent and no error", found, err)
	}
}

// A developer can drop a file in by hand to watch the server use it. The
// form is the one pinned for every adapter that writes bytes.
func TestALocalFileWrittenByHandIsRead(t *testing.T) {
	path := localFile(t)
	const byHand = `{
  "refreshToken": "1//0stored",
  "email": "admin@example.com",
  "reconnectedAt": "2026-12-04T09:30:00Z"
}
`
	if err := os.WriteFile(path, []byte(byHand), 0o600); err != nil {
		t.Fatal(err)
	}

	got, found, err := connectionstore.NewFile(path).Load(context.Background())

	if err != nil || !found || !same(got, reconnected()) {
		t.Errorf("Load = %+v found = %v err = %v, want the Google Connection in the file", got, found, err)
	}
}

// The file holds a refresh token, which grants access to the Admin's Drive:
// nobody but the developer may read it, whatever was there before.
func TestALocalFileIsReadableByItsOwnerOnly(t *testing.T) {
	path := localFile(t)
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := connectionstore.NewFile(path).Save(context.Background(), reconnected()); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
}

// The Admin is only told a Reconnect worked when the save did, and a save
// that did not must not cost them the Google Connection they had.
func TestALocalFileSaveThatFailsLeavesThePreviousGoogleConnectionInPlace(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to a read-only directory")
	}
	path := localFile(t)
	ctx := context.Background()
	store := connectionstore.NewFile(path)
	if err := store.Save(ctx, reconnected()); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	err := store.Save(ctx, connectionstore.Connection{RefreshToken: "1//0newer", Email: "someone-else@example.com"})

	if err == nil {
		t.Error("Save err = nil, want the save failure")
	}
	if err != nil && strings.Contains(err.Error(), "1//0newer") {
		t.Errorf("Save err = %v, which must not carry the refresh token", err)
	}
	got, found, err := store.Load(ctx)
	if err != nil || !found || !same(got, reconnected()) {
		t.Errorf("Load = %+v found = %v err = %v, want the Google Connection saved before the failure", got, found, err)
	}
}

// A file that is there but is not a stored Google Connection is a store
// that cannot be read, which the resolver logs: the error must not repeat
// what the file holds.
func TestALocalFileThatIsNotAStoredGoogleConnectionCannotBeRead(t *testing.T) {
	path := localFile(t)
	if err := os.WriteFile(path, []byte(`refreshToken = 1//0pasted-without-the-json`), 0o600); err != nil {
		t.Fatal(err)
	}
	var store connectionstore.Store = connectionstore.NewFile(path)

	_, found, err := store.Load(context.Background())

	if err == nil || found {
		t.Errorf("Load: found = %v err = %v, want a read failure and nothing found", found, err)
	}
	if err != nil && strings.Contains(err.Error(), "pasted") {
		t.Errorf("Load: err = %v, which must not repeat the file's contents", err)
	}
}

// Every request builds its own adapter, so what one saved has to be there
// for the next one, read from the file.
func TestALocalFileKeepsTheGoogleConnectionSavedToIt(t *testing.T) {
	path := localFile(t)
	ctx := context.Background()

	if err := connectionstore.NewFile(path).Save(ctx, reconnected()); err != nil {
		t.Fatal(err)
	}

	var store connectionstore.Store = connectionstore.NewFile(path)
	got, found, err := store.Load(ctx)
	if err != nil || !found || !same(got, reconnected()) {
		t.Errorf("Load = %+v found = %v err = %v, want the saved Google Connection", got, found, err)
	}
	left, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(left) != 1 || left[0].Name() != ".google-connection.local.json" {
		t.Errorf("files beside it = %v err = %v, want the one file and no copy of the refresh token left over", left, err)
	}
}

// checkout makes a directory that looks to a function like the app's
// checkout (vercel.json sits at its root) and returns it.
func checkout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "vercel.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// running sets what tells a function where it runs: Vercel's VERCEL_ENV,
// and the variable `vercel dev` gives a Go function it starts. BLOB_STORE_ID
// is set as it is once a developer has pulled the project's variables.
func running(t *testing.T, vercelEnv, devPortFile string) {
	t.Helper()
	t.Setenv("VERCEL_ENV", vercelEnv)
	t.Setenv("VERCEL_DEV_PORT_FILE", devPortFile)
	t.Setenv("BLOB_STORE_ID", "store_abc123")
}

// `vercel dev` starts a Go function with no VERCEL_ENV at all, from a
// scratch directory inside the checkout's .vercel folder. The Google
// Connection still belongs in the one git-ignored file at the checkout's
// root (spec, user story 35).
func TestUnderVercelDevTheChooserPicksTheLocalFileAtTheCheckoutsRoot(t *testing.T) {
	root := checkout(t)
	scratch := filepath.Join(root, ".vercel", "cache", "go", "1a2b3c4d")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(scratch)
	running(t, "", filepath.Join(os.TempDir(), "vercel-dev-port-5e6f"))

	choice := connectionstore.FromEnv()

	if choice.Kind != connectionstore.LocalFile || choice.Store == nil {
		t.Fatalf("choice = %+v, want the local file", choice)
	}
	if err := choice.Store.Save(context.Background(), reconnected()); err != nil {
		t.Fatal(err)
	}
	got, found, err := connectionstore.NewFile(filepath.Join(root, ".google-connection.local.json")).Load(context.Background())
	if err != nil || !found || !same(got, reconnected()) {
		t.Errorf(".google-connection.local.json at the root = %+v found = %v err = %v, want what the chosen store saved", got, found, err)
	}
}

// VERCEL_ENV=development is Vercel's own name for local development: a
// function has it when the developer's variables came from Vercel's
// "Development" environment, or when they wrote it in .env.
func TestVercelEnvDevelopmentChoosesTheLocalFile(t *testing.T) {
	t.Chdir(checkout(t))
	running(t, "development", "")

	choice := connectionstore.FromEnv()

	if choice.Kind != connectionstore.LocalFile || choice.Store == nil {
		t.Errorf("choice = %+v, want the local file", choice)
	}
}

// Production and Preview share the Household's real Google Connection. No
// file on a function's disk may stand in for it there.
func TestTheLocalFileIsNeverChosenInProductionOrPreview(t *testing.T) {
	for _, vercelEnv := range []string{"production", "preview"} {
		t.Run(vercelEnv, func(t *testing.T) {
			root := checkout(t)
			if err := connectionstore.NewFile(filepath.Join(root, ".google-connection.local.json")).Save(context.Background(), reconnected()); err != nil {
				t.Fatal(err)
			}
			t.Chdir(root)
			running(t, vercelEnv, "")

			choice := connectionstore.FromEnv()

			if _, isFile := choice.Store.(*connectionstore.File); isFile || choice.Kind == connectionstore.LocalFile {
				t.Errorf("choice = %+v, want anything but the local file", choice)
			}
		})
	}
}

// `vercel env pull` writes the deployed app's variables into a file, and a
// developer who copies them into .env hands every local function
// VERCEL_ENV=production (or preview) and the Household's BLOB_STORE_ID. The
// Go dev server's own variable outranks all of it: a function `vercel dev`
// started is local development whatever VERCEL_ENV says, and local
// development never reads or writes the Household's Blob store.
func TestUnderVercelDevTheLocalFileIsChosenWhateverVercelEnvSays(t *testing.T) {
	for _, vercelEnv := range []string{"production", "preview", "development", "staging", ""} {
		t.Run("VERCEL_ENV="+vercelEnv, func(t *testing.T) {
			t.Chdir(checkout(t))
			running(t, vercelEnv, filepath.Join(os.TempDir(), "vercel-dev-port-5e6f"))

			choice := connectionstore.FromEnv()

			if _, isFile := choice.Store.(*connectionstore.File); !isFile || choice.Kind != connectionstore.LocalFile {
				t.Errorf("choice = %+v, want the local file", choice)
			}
		})
	}
}

// The same with nowhere to keep the local file (no checkout above the
// working directory): there is then no store at all. It is never the cue to
// fall through to the Household's.
func TestUnderVercelDevOutsideACheckoutThereIsNoStoreAndNeverTheBlobStore(t *testing.T) {
	for _, vercelEnv := range []string{"production", "preview", ""} {
		t.Run("VERCEL_ENV="+vercelEnv, func(t *testing.T) {
			t.Chdir(t.TempDir())
			running(t, vercelEnv, filepath.Join(os.TempDir(), "vercel-dev-port-5e6f"))

			choice := connectionstore.FromEnv()

			if choice.Kind != connectionstore.None || choice.Store != nil {
				t.Errorf("choice = %+v, want no store", choice)
			}
		})
	}
}

// `go test`, and any host that does not say what it is, get no local file:
// only a positive sign of local development selects it.
func TestWithNoSignOfLocalDevelopmentTheLocalFileIsNotChosen(t *testing.T) {
	root := checkout(t)
	if err := connectionstore.NewFile(filepath.Join(root, ".google-connection.local.json")).Save(context.Background(), reconnected()); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	running(t, "", "")

	choice := connectionstore.FromEnv()

	if _, isFile := choice.Store.(*connectionstore.File); isFile || choice.Kind == connectionstore.LocalFile {
		t.Errorf("choice = %+v, want anything but the local file", choice)
	}
}

// A refresh token is not written to wherever a process happens to have been
// started: with no checkout to keep the file in, there is no store.
func TestLocalDevelopmentOutsideACheckoutHasNoLocalFile(t *testing.T) {
	t.Chdir(t.TempDir())
	running(t, "development", "")

	choice := connectionstore.FromEnv()

	if _, isFile := choice.Store.(*connectionstore.File); isFile || choice.Kind == connectionstore.LocalFile {
		t.Errorf("choice = %+v, want anything but the local file", choice)
	}
}
