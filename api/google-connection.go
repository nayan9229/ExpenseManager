package handler

import (
	"net/http"

	"github.com/nayan9229/ExpenseManager/pkg/googleconnection"
)

// GoogleConnection serves /api/google-connection: whether the Household's
// Google Connection is alive and as which account, the start of a Reconnect,
// and Google's return from it. The Session guard (and the signed state that
// stands in for it on Google's return) lives inside the package handler so
// the tests prove it.
func GoogleConnection(w http.ResponseWriter, r *http.Request) {
	googleconnection.Handler(w, r)
}
