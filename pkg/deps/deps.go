// Package deps is the composition root for the Google-backed functions: it
// turns the environment into the Household's Books (the production Ledger
// and ReceiptStore seams of each), the connection resolver behind them and
// the deployment's Connection Store. Handlers call FromEnv once per request
// after the Session check, so a missing variable becomes a 500
// SERVER_MISCONFIGURED, never a panic.
//
// It is also the one place that knows which Drive folder a request works
// in: a function is handed its Ledger, Receipt Store and folder by
// Books.For, and never reads the folder or the `GOOGLE_SHEET_ID` override
// itself.
package deps

import (
	"context"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
	"github.com/nayan9229/ExpenseManager/pkg/receiptstore"
)

// Deps are what the environment gives a function.
type Deps struct {
	// Books hands each request the Book it works on (Books.For): the only
	// way a function reaches a Ledger or a Receipt Store.
	Books Books
	// FolderID is the Household's Drive folder (GOOGLE_DRIVE_FOLDER_ID),
	// which is the Family Book's. It is here for the Reconnect's ownership
	// check alone, which never follows the request's Book (ADR-0005).
	FolderID string
	// Google is the configuration the seams were built from, for the one
	// function (google-connection) that also needs the OAuth client itself.
	// It holds the client secret: never log it.
	Google googleclient.Config
	// Resolver is the connection resolver every Book's Ledger and Receipt
	// Store reach Google through: the oauth2.TokenSource for the resolved
	// Google Connection.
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
		checkFolder: func(ctx context.Context, folderID string) error {
			return googleclient.CheckFolder(ctx, svc.Drive, folderID)
		},
		listed: instanceList,
	}
}
