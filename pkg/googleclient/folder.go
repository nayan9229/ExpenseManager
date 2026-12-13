package googleclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
)

// ErrFolderUnreachable means Google answered that a Drive folder a call was
// about cannot be reached by the Google Connection: it does not exist (a
// mistyped ID), it is in the trash, it is not a folder, or the account
// cannot see it or write in it (it belongs to another Google account). The
// Google Connection itself works; only that folder is out of reach
// (ADR-0005: a Book whose folder cannot be reached fails on its own).
var ErrFolderUnreachable = errors.New("googleclient: the folder cannot be reached")

// FolderUnreachable marks err, a Drive failure about a folder, as that
// folder being out of reach. Its message stays err's own, word for word.
func FolderUnreachable(err error) error { return folderUnreachable{err} }

type folderUnreachable struct{ err error }

func (e folderUnreachable) Error() string   { return e.err.Error() }
func (e folderUnreachable) Unwrap() []error { return []error{ErrFolderUnreachable, e.err} }

// refusesFolder reports whether err is Drive refusing a call because of the
// folder it names (the parent of a search or of a new file, or the file
// asked for), as opposed to the Google Connection or Google itself failing:
//
//   - 404, any reason: "File not found: <id>." Drive's answer when the ID
//     does not exist or the account has no read access to it.
//   - 403 insufficientFilePermissions: the account can see the folder but
//     may not add to it (shared with it read-only).
//
// Rate limits, quota, a missing scope (all 403 with other reasons), 401
// and 5xx are not about the folder and stay as they are.
// (https://developers.google.com/workspace/drive/api/guides/handle-errors)
func refusesFolder(err error) bool {
	var gerr *googleapi.Error
	if !errors.As(err, &gerr) {
		return false
	}
	if gerr.Code == http.StatusNotFound {
		return true
	}
	if gerr.Code != http.StatusForbidden {
		return false
	}
	for _, item := range gerr.Errors {
		if item.Reason == "insufficientFilePermissions" {
			return true
		}
	}
	return false
}

// aboutFolder wraps a Drive failure of a call about a folder: marked as the
// folder being out of reach when Drive said so, else as it was.
func aboutFolder(err error) error {
	if refusesFolder(err) {
		return FolderUnreachable(err)
	}
	return err
}

// CheckFolder asks Drive whether folderID is a folder the Google Connection
// can reach: nil when it is a folder outside the trash. A folder Drive does
// not show this account, one in the trash, and an ID that is not a folder
// are ErrFolderUnreachable; any other failure is returned as it came.
func CheckFolder(ctx context.Context, svc *drive.Service, folderID string) error {
	f, err := svc.Files.Get(folderID).Fields("id,mimeType,trashed").SupportsAllDrives(true).Context(ctx).Do()
	if err != nil {
		return aboutFolder(fmt.Errorf("drive: get folder %s: %w", folderID, err))
	}
	if f.Trashed {
		return FolderUnreachable(fmt.Errorf("drive: folder %s is in the trash", folderID))
	}
	if f.MimeType != FolderMIME {
		return FolderUnreachable(fmt.Errorf("drive: %s is not a folder", folderID))
	}
	return nil
}
