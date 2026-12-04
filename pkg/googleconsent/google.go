package googleconsent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
)

// Google is the production Consent: the deployment's existing OAuth client
// talking to Google's consent screen, token endpoint and Drive.
type Google struct {
	clientID, clientSecret string
	// authURL and tokenURL are Google's consent screen and token endpoint,
	// and driveEndpoint the Drive API (blank for Google's own); tests point
	// them at a stand-in.
	authURL, tokenURL, driveEndpoint string
	// connection reaches Google as the resolved Google Connection, for
	// ConnectedAs only. A new grant is never examined with it.
	connection *http.Client
}

// New returns the Consent for the OAuth client cfg names. connection is the
// HTTP client that acts as the Google Connection the Household uses today
// (the connection resolver's Client), which ConnectedAs asks Google about.
func New(cfg googleclient.Config, connection *http.Client) *Google {
	return &Google{
		clientID:     cfg.ClientID,
		clientSecret: cfg.ClientSecret,
		authURL:      google.Endpoint.AuthURL,
		tokenURL:     google.Endpoint.TokenURL,
		connection:   connection,
	}
}

// ConnectedAs implements Consent. A dead Google Connection comes back as the
// resolver reported it, so errors.Is(err, googleclient.ErrDisconnected)
// recognises it.
func (g *Google) ConnectedAs(ctx context.Context) (string, error) {
	svc, err := g.drive(ctx, g.connection)
	if err != nil {
		return "", err
	}
	return account(ctx, svc)
}

// oauth is the OAuth client for a flow that returns to returnAddress. Google
// requires the same return address on the consent screen and on the
// exchange, and refuses one that is not registered on the client.
func (g *Google) oauth(returnAddress string) *oauth2.Config {
	return &oauth2.Config{
		ClientID:     g.clientID,
		ClientSecret: g.clientSecret,
		Endpoint:     oauth2.Endpoint{AuthURL: g.authURL, TokenURL: g.tokenURL, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL:  returnAddress,
		Scopes:       googleclient.Scopes(),
	}
}

// Address implements Consent. Offline access with the consent prompt forced
// is what makes Google issue a refresh token on every grant, not only on an
// account's first. The account chooser is forced as well (`prompt` takes a
// space-delimited list): a phone signed in to a single Google account would
// otherwise skip it, and an Admin sent back for picking the wrong account
// could not pick another
// (https://developers.google.com/identity/protocols/oauth2/web-server#creatingclient).
func (g *Google) Address(returnAddress, state string) string {
	return g.oauth(returnAddress).AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "select_account consent"))
}

// Exchange implements Consent.
func (g *Google) Exchange(ctx context.Context, returnAddress, code, folderID string) (Grant, error) {
	token, err := g.oauth(returnAddress).Exchange(ctx, code)
	if err != nil {
		return Grant{}, exchangeFailed(err)
	}
	if token.RefreshToken == "" {
		return Grant{}, ErrNoRefreshToken
	}
	if !grantsEverything(token) {
		return Grant{}, ErrPartialGrant
	}
	// Ask Drive as the account that has just granted access, with the very
	// access token the exchange returned.
	svc, err := g.drive(ctx, oauth2.NewClient(ctx, oauth2.StaticTokenSource(token)))
	if err != nil {
		return Grant{}, err
	}
	email, err := account(ctx, svc)
	if err != nil {
		return Grant{}, err
	}
	owns, err := ownsFolder(ctx, svc, folderID)
	if err != nil {
		return Grant{}, fmt.Errorf("googleconsent: ask who owns the folder: %w", err)
	}
	return Grant{RefreshToken: token.RefreshToken, Email: email, OwnsFolder: owns}, nil
}

// exchangeFailed is the error for a code Google did not exchange. Google's
// own words are left out on purpose: a refusal's body is not ours to vouch
// for, and this request carried the code and the client secret.
func exchangeFailed(err error) error {
	var refusal *oauth2.RetrieveError
	if errors.As(err, &refusal) {
		status := 0
		if refusal.Response != nil {
			status = refusal.Response.StatusCode
		}
		return fmt.Errorf("googleconsent: Google refused the code (HTTP %d)", status)
	}
	return fmt.Errorf("googleconsent: exchange the code: %w", err)
}

// grantsEverything reports whether token covers every scope a Google
// Connection needs. Google lists what was granted in the answer's `scope`;
// an answer without it grants what was asked (RFC 6749, section 5.1).
func grantsEverything(token *oauth2.Token) bool {
	listed, _ := token.Extra("scope").(string)
	if listed == "" {
		return true
	}
	granted := strings.Fields(listed)
	for _, needed := range googleclient.Scopes() {
		if !slices.Contains(granted, needed) {
			return false
		}
	}
	return true
}

// account names the Google account svc acts as. Drive's `about` is the one
// identity call the two scopes of a Google Connection allow; Google's
// userinfo endpoint would need a third.
func account(ctx context.Context, svc *drive.Service) (string, error) {
	about, err := svc.About.Get().Fields("user(emailAddress)").Context(ctx).Do()
	if err != nil {
		return "", fmt.Errorf("googleconsent: name the Google account: %w", err)
	}
	if about.User == nil || about.User.EmailAddress == "" {
		return "", errors.New("googleconsent: Google did not name the account")
	}
	return about.User.EmailAddress, nil
}

// ownsFolder reports whether the account svc acts as owns folderID in its
// own My Drive. A folder inside a Shared Drive is owned by the drive, not by
// a person, so it is never owned here whatever the answer claims; a folder
// the account cannot see is Drive's 404.
func ownsFolder(ctx context.Context, svc *drive.Service, folderID string) (bool, error) {
	// supportsAllDrives makes a Shared Drive folder visible, so that case is
	// refused for what it is and not as a "not found".
	folder, err := svc.Files.Get(folderID).Fields("id,ownedByMe,driveId").SupportsAllDrives(true).Context(ctx).Do()
	var refusal *googleapi.Error
	if errors.As(err, &refusal) && refusal.Code == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return folder.OwnedByMe && folder.DriveId == "", nil
}

// drive is the Drive API reached through client, acting as whoever its
// access tokens belong to.
func (g *Google) drive(ctx context.Context, client *http.Client) (*drive.Service, error) {
	options := []option.ClientOption{option.WithHTTPClient(client)}
	if g.driveEndpoint != "" {
		options = append(options, option.WithEndpoint(g.driveEndpoint))
	}
	svc, err := drive.NewService(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("googleconsent: drive: %w", err)
	}
	return svc, nil
}
