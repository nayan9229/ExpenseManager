package googleclient

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"golang.org/x/oauth2"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"
)

// Services are the two Google APIs the app talks to, sharing one OAuth client.
type Services struct {
	Drive  *drive.Service
	Sheets *sheets.Service
	// HTTP is the OAuth client both services use, for the raw requests the
	// libraries do not cover (the resumable upload initiation).
	HTTP *http.Client
}

// scopes match what SETUP_GUIDE.md mints the refresh token with. `drive.file`
// would be narrower but cannot write into a folder the app did not create
// (https://developers.google.com/workspace/drive/api/guides/api-specific-auth).
var scopes = []string{drive.DriveScope, sheets.SpreadsheetsScope}

// Scopes are the Google scopes every Google Connection is granted with: the
// ones first-time setup mints GOOGLE_REFRESH_TOKEN with, and so the ones a
// Reconnect asks Google for again.
func Scopes() []string { return slices.Clone(scopes) }

// NewServices builds Drive and Sheets services that authenticate with the
// Google Connection resolver resolves. No network call happens until the
// first API request.
func NewServices(ctx context.Context, resolver *Resolver) (Services, error) {
	client := oauth2.NewClient(ctx, resolver)
	driveSvc, err := drive.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return Services{}, fmt.Errorf("googleclient: drive: %w", err)
	}
	sheetsSvc, err := sheets.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return Services{}, fmt.Errorf("googleclient: sheets: %w", err)
	}
	return Services{Drive: driveSvc, Sheets: sheetsSvc, HTTP: client}, nil
}
