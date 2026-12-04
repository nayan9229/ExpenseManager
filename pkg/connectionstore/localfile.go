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

// Load implements Store. The file is read on every call.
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
// unknown) is not one.
//
// The first sign is VERCEL_DEV_PORT_FILE, which the Go builder's dev server
// (@vercel/go 24.0.0, startDevServer) gives every Go function `vercel dev`
// starts and which no deployment has. It outranks VERCEL_ENV, because under
// `vercel dev` (CLI 65.0.0 and 68.6.0, read in its source) a function's
// VERCEL_ENV is whatever the developer's shell and .env hold: nothing as a
// rule, but `production` or `preview` once the deployed app's variables have
// been pulled into .env, and those must not send a developer's machine to
// the Household's Blob store.
//
// The second is VERCEL_ENV=development, Vercel's own name for local
// development. It is the manual switch for a machine where the first sign is
// missing: the dev server removes the variable again when its port pipe
// fails, and a developer there writes VERCEL_ENV=development in .env.
func localDevelopment() bool {
	if os.Getenv("VERCEL_DEV_PORT_FILE") != "" {
		return true
	}
	return strings.TrimSpace(os.Getenv("VERCEL_ENV")) == "development"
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
