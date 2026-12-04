package endpoint_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nayan9229/ExpenseManager/pkg/endpoint"
)

func TestTheOriginIsTheOneTheBrowserUsed(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(*http.Request)
		want    string
	}{
		{"a request with no forwarding headers is https on its own host", func(*http.Request) {}, "https://family.example"},
		{"a proxy that forwarded plain http (vercel dev)", func(r *http.Request) {
			r.Host = "localhost:3000"
			r.Header.Set("X-Forwarded-Proto", "http")
		}, "http://localhost:3000"},
		{"a proxy that names the host the browser asked for", func(r *http.Request) {
			r.Host = "internal.vercel.invalid"
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-Host", "family.example")
		}, "https://family.example"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "https://family.example/api/thing", nil)
		c.prepare(req)

		scheme, host := endpoint.Origin(req)

		if got := scheme + "://" + host; got != c.want {
			t.Errorf("%s: origin = %q, want %q", c.name, got, c.want)
		}
	}
}
