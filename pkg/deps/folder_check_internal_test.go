package deps

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
	"google.golang.org/api/sheets/v4"

	"github.com/nayan9229/ExpenseManager/pkg/googleclient"
	"github.com/nayan9229/ExpenseManager/pkg/googleerror"
	"github.com/nayan9229/ExpenseManager/pkg/ledger"
)

// In production a Book's folder is asked about through Drive, by its ID,
// and Family's never is.
func TestTheProductionFolderCheckAsksDriveAboutTheBooksFolder(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":{"code":404,"message":"File not found: home-build-folder.","errors":[{"reason":"notFound"}]}}`))
	}))
	t.Cleanup(srv.Close)
	ctx := context.Background()
	driveSvc, err := drive.NewService(ctx, option.WithEndpoint(srv.URL), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	sheetsSvc, err := sheets.NewService(ctx, option.WithEndpoint(srv.URL), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	books := overGoogle(googleclient.Services{Drive: driveSvc, Sheets: sheetsSvc, HTTP: srv.Client()}, googleclient.Config{DriveFolderID: "family-folder"})
	family := books.open("family-folder", "", ledger.KindMonthly, nil)
	homeBuild := books.open("home-build-folder", "Home Build", ledger.KindWhole, family.Ledger)

	if err := family.CheckFolder(ctx); err != nil || len(asked) != 0 {
		t.Errorf("Family's folder check = %v after %q, want nil and no call", err, asked)
	}
	err = homeBuild.CheckFolder(ctx)

	var unreachable *googleerror.BookUnreachable
	if !errors.As(err, &unreachable) || unreachable.Book != "Home Build" {
		t.Errorf("Home Build's folder check = %v, want Home Build out of reach", err)
	}
	if len(asked) != 1 || asked[0] != "/files/home-build-folder" {
		t.Errorf("asked Drive %q, want only about the folder home-build-folder", asked)
	}
}
