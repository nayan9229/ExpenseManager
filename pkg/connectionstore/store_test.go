package connectionstore_test

import (
	"encoding/json"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/connectionstore"
)

// Production and Preview share one stored object and every adapter that
// writes bytes must agree on them, so the field names are pinned here.
func TestTheStoredGoogleConnectionIsOneJSONObjectWithThreeFields(t *testing.T) {
	const stored = `{"refreshToken":"1//0stored","email":"admin@example.com","reconnectedAt":"2026-12-04T09:30:00Z"}`

	raw, err := json.Marshal(reconnected())
	if err != nil || string(raw) != stored {
		t.Errorf("stored form = %s err = %v, want %s", raw, err, stored)
	}

	var got connectionstore.Connection
	if err := json.Unmarshal([]byte(stored), &got); err != nil {
		t.Fatal(err)
	}
	want := reconnected()
	if got.RefreshToken != want.RefreshToken || got.Email != want.Email || !got.ReconnectedAt.Equal(want.ReconnectedAt) {
		t.Errorf("read back = %+v, want %+v", got, want)
	}
}
