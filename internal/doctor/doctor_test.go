package doctor

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRedirectsAreOnlyFollowedOnTheSameHost(t *testing.T) {
	elsewhere := httptest.NewServer(http.NotFoundHandler())
	defer elsewhere.Close()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, elsewhere.URL, http.StatusMovedPermanently)
		case "/local":
			http.Redirect(w, r, "/ok", http.StatusFound)
		}
	}))
	defer site.Close()

	for path, want := range map[string]int{"/away": http.StatusMovedPermanently, "/local": http.StatusOK} {
		resp, err := siteClient(false).Get(site.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: status %d, want %d", path, resp.StatusCode, want)
		}
	}
}
