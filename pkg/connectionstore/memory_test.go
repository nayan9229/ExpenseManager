package connectionstore_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

func reconnected() connectionstore.Connection {
	return connectionstore.Connection{
		RefreshToken:  "1//0stored",
		Email:         "admin@example.com",
		ReconnectedAt: time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
	}
}

func TestAStoreNobodyHasSavedToAnswersAbsentWithoutAnError(t *testing.T) {
	var store connectionstore.Store = connectionstore.NewMemory()

	_, found, err := store.Load(context.Background())

	if err != nil || found {
		t.Fatalf("found = %v err = %v, want absent and no error", found, err)
	}
}

func TestAStoreThatCannotBeReadSaysSoOnBothLoads(t *testing.T) {
	memory := connectionstore.NewMemory()
	ctx := context.Background()
	if err := memory.Save(ctx, reconnected()); err != nil {
		t.Fatal(err)
	}
	outage := errors.New("blob: 503 store unavailable")
	memory.LoadErr = outage
	var store connectionstore.Store = memory

	if _, found, err := store.Load(ctx); !errors.Is(err, outage) || found {
		t.Errorf("Load: found = %v err = %v, want the read failure and nothing found", found, err)
	}
	if _, found, err := store.LoadFresh(ctx); !errors.Is(err, outage) || found {
		t.Errorf("LoadFresh: found = %v err = %v, want the read failure and nothing found", found, err)
	}
}

func TestASaveThatFailsLeavesThePreviousGoogleConnectionInPlace(t *testing.T) {
	memory := connectionstore.NewMemory()
	ctx := context.Background()
	if err := memory.Save(ctx, reconnected()); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("blob: 403 store locked")
	memory.SaveErr = refused
	var store connectionstore.Store = memory

	err := store.Save(ctx, connectionstore.Connection{RefreshToken: "1//0newer", Email: "someone-else@example.com"})

	if !errors.Is(err, refused) {
		t.Errorf("Save err = %v, want the save failure", err)
	}
	got, found, err := store.Load(ctx)
	if err != nil || !found || got != reconnected() {
		t.Errorf("Load = %+v found = %v err = %v, want the Google Connection saved before the failure", got, found, err)
	}
}

// The resolver's rules are about when the store is read (once per instance,
// then fresh on a rejection), so the fake has to be able to say.
func TestMemoryCountsPlainAndFreshLoadsApart(t *testing.T) {
	memory := connectionstore.NewMemory()
	ctx := context.Background()

	_, _, _ = memory.Load(ctx)
	_, _, _ = memory.Load(ctx)
	_, _, _ = memory.LoadFresh(ctx)

	if memory.Loads != 2 || memory.FreshLoads != 1 {
		t.Errorf("Loads = %d FreshLoads = %d, want 2 and 1", memory.Loads, memory.FreshLoads)
	}
}

// The Blob adapter authenticates every call with the credential in the
// context it is handed, so the fake says which credential each call carried.
func TestMemoryRecordsTheCredentialEachCallCarried(t *testing.T) {
	memory := connectionstore.NewMemory()
	ctx := context.Background()

	_, _, _ = memory.Load(connectionstore.WithCredential(ctx, "oidc-1"))
	_, _, _ = memory.LoadFresh(connectionstore.WithCredential(ctx, "oidc-2"))
	_ = memory.Save(ctx, reconnected())

	if want := []string{"oidc-1", "oidc-2", ""}; !slices.Equal(memory.Credentials, want) {
		t.Errorf("Credentials = %q, want %q", memory.Credentials, want)
	}
}

func TestASavedGoogleConnectionIsWhatLoadReturns(t *testing.T) {
	var store connectionstore.Store = connectionstore.NewMemory()
	ctx := context.Background()

	if err := store.Save(ctx, reconnected()); err != nil {
		t.Fatal(err)
	}

	got, found, err := store.Load(ctx)
	if err != nil || !found || got != reconnected() {
		t.Fatalf("Load = %+v found = %v err = %v, want the saved Google Connection", got, found, err)
	}
	fresh, found, err := store.LoadFresh(ctx)
	if err != nil || !found || fresh != reconnected() {
		t.Fatalf("LoadFresh = %+v found = %v err = %v, want the saved Google Connection", fresh, found, err)
	}
}
