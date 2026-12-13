// Package deps is the composition root for the Google-backed functions: it
// turns the environment into the production Ledger and ReceiptStore seams,
// the connection resolver behind them and the deployment's Connection Store.
// Handlers call FromEnv once per request after the Session check, so a
// missing variable becomes a 500 SERVER_MISCONFIGURED, never a panic.
package deps

import (
	"context"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// Deps are the seams a handler needs plus the folder they live in.
type Deps struct {
	Store  receiptstore.Store
	Ledger ledger.Ledger
	// Books hands each request the Book it works on (Books.For).
	Books Books
	// FolderID is the Household's Drive folder (GOOGLE_DRIVE_FOLDER_ID).
	FolderID string
	// Google is the configuration the seams were built from, for the one
	// function (google-connection) that also needs the OAuth client itself.
	// It holds the client secret: never log it.
	Google googleclient.Config
	// Resolver is the connection resolver Store and Ledger reach Google
	// through: the oauth2.TokenSource for the resolved Google Connection.
	Resolver *googleclient.Resolver
	// Connections is the Connection Store the environment chose. Its Kind is
	// connectionstore.None, and its Store nil, on a deployment with nowhere
	// to store a Google Connection.
	Connections connectionstore.Choice
}

// FromEnv builds the production seams for the request whose context is ctx.
// The resolver keeps ctx for its Connection Store reads, so it must be the
// request's own (endpoint.WithFunctionIdentity puts the function's identity
// in it). The error names every missing GOOGLE_* variable.
func FromEnv(ctx context.Context) (Deps, error) {
	cfg, err := googleclient.ConfigFromEnv()
	if err != nil {
		return Deps{}, err
	}
	connections := connectionstore.FromEnv()
	resolver := googleclient.NewResolver(ctx, cfg, connections.Store)
	svc, err := googleclient.NewServices(ctx, resolver)
	if err != nil {
		return Deps{}, err
	}
	return Deps{
		Store:       receiptstore.NewDrive(svc.Drive, svc.HTTP),
		Ledger:      ledger.NewSheets(svc.Sheets, svc.Drive, cfg.DriveFolderID, cfg.SheetID),
		Books:       overGoogle(svc, cfg),
		FolderID:    cfg.DriveFolderID,
		Google:      cfg,
		Resolver:    resolver,
		Connections: connections,
	}, nil
}

// overGoogle is the Household's Books in the Admin's Drive. The Family Book
// is the folder the environment names, and GOOGLE_SHEET_ID is its Ledger's
// alone: every other Book's Ledger is found by name inside its own folder.
func overGoogle(svc googleclient.Services, cfg googleclient.Config) Books {
	store := receiptstore.NewDrive(svc.Drive, svc.HTTP)
	return Books{
		FamilyFolderID: cfg.DriveFolderID,
		Open: func(folderID string) Book {
			sheetID := ""
			if folderID == cfg.DriveFolderID {
				sheetID = cfg.SheetID
			}
			return Book{
				Ledger:   ledger.NewSheets(svc.Sheets, svc.Drive, folderID, sheetID),
				Store:    store,
				FolderID: folderID,
			}
		},
	}
}
