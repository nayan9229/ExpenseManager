package ledger

import "errors"

// ErrNotFound means the Ledger spreadsheet (or one of its tabs) does not
// exist yet: Bootstrap has not run against this folder.
var ErrNotFound = errors.New("ledger: not found; run Bootstrap")

// ErrKindMismatch means Ensure found a Ledger set up as the other kind of
// Book than its layout's: its Categories Budget column is headed as the
// other kind's. Ensure wrote nothing.
var ErrKindMismatch = errors.New("ledger: set up as the other kind of Book")
