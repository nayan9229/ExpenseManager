package connectionstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// File is the local-file Connection Store: the stored Google Connection as
// one JSON object in a file on a developer's machine, so a Reconnect on
// localhost never touches the Household's real one.
type File struct {
	path string
}

// NewFile returns the store kept in the file at path. Nothing is read or
// created until the first call.
func NewFile(path string) *File { return &File{path: path} }

// Load implements Store.
func (f *File) Load(context.Context) (Connection, bool, error) {
	raw, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Connection{}, false, nil
	}
	if err != nil {
		return Connection{}, false, fmt.Errorf("connectionstore: local file: %w", err)
	}
	var conn Connection
	if err := json.Unmarshal(raw, &conn); err != nil {
		// The JSON error is left out on purpose: it quotes what it found, and
		// the file holds a refresh token.
		return Connection{}, false, fmt.Errorf("connectionstore: local file: %s is not a stored Google Connection", filepath.Base(f.path))
	}
	return conn, true, nil
}

// LoadFresh implements Store. Nothing caches the file, so it answers as
// Load does.
func (f *File) LoadFresh(ctx context.Context) (Connection, bool, error) { return f.Load(ctx) }

// Save implements Store. The Google Connection is written to a new file
// beside the old one, which it then replaces in one step: a save that fails
// leaves the previous one in place, and the file is the developer's alone to
// read (it holds a refresh token) whatever permissions the old one had.
func (f *File) Save(_ context.Context, conn Connection) error {
	raw, err := json.MarshalIndent(conn, "", "  ")
	if err != nil {
		return fmt.Errorf("connectionstore: local file: %w", err)
	}
	// os.CreateTemp creates the file with mode 0600.
	next, err := os.CreateTemp(filepath.Dir(f.path), filepath.Base(f.path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("connectionstore: local file: %w", err)
	}
	// Gone already once the rename has happened.
	defer os.Remove(next.Name())
	_, err = next.Write(append(raw, '\n'))
	if closeErr := next.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(next.Name(), f.path)
	}
	if err != nil {
		return fmt.Errorf("connectionstore: local file: %w", err)
	}
	return nil
}

// localFileName is the local Connection Store file, at the checkout's root.
// .gitignore names it: it holds a refresh token.
const localFileName = ".google-connection.local.json"

// localFileStore is the local-development branch of FromEnv: the local-file
// Connection Store, and whether this is a developer's machine running the
// app from a checkout.
func localFileStore() (Store, bool) {
	if !localDevelopment() {
		return nil, false
	}
	root, ok := checkoutRoot()
	if !ok {
		return nil, false
	}
	return NewFile(filepath.Join(root, localFileName)), true
}

// localDevelopment reports whether this is a developer's machine. It takes
// a positive sign of it: a host that says nothing (`go test`, anything
// unknown) is not one, and Production and Preview never are.
//
// VERCEL_ENV decides when it is set: `development` is local development,
// `production` and `preview` are not. But `vercel dev` (CLI 65.0.0 and
// 68.6.0, read in its source) sets VERCEL_ENV=development for the front
// end's dev command only. A function it starts gets the developer's shell
// environment plus what .env holds, so with a .env file, which is how this
// app is run locally, it has VERCEL_ENV only if the developer wrote it
// there. What every Go function it starts does get is VERCEL_DEV_PORT_FILE,
// from the Go builder (@vercel/go 24.0.0, startDevServer), which no
// deployment has. That is the sign used when VERCEL_ENV is not set. (On a
// machine where the builder's port pipe fails, it removes the variable
// again; VERCEL_ENV=development in .env is the way there.)
func localDevelopment() bool {
	switch strings.TrimSpace(os.Getenv("VERCEL_ENV")) {
	case "development":
		return true
	case "":
		return os.Getenv("VERCEL_DEV_PORT_FILE") != ""
	default:
		return false
	}
}

// checkoutRoot returns the nearest directory at or above the working
// directory that holds vercel.json. `vercel dev` runs a Go function from a
// scratch directory of its own (.vercel/cache/go/<random> under the
// checkout), so the working directory itself is not where the file belongs.
func checkoutRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "vercel.json")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
