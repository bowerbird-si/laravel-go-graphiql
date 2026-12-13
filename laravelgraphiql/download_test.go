package laravelgraphiql

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDownloadClientStripsProxyAuthorizationOnRedirect(t *testing.T) {
	t.Parallel()

	const header = "Proxy-Authorization"
	const fixture = "test-proxy-credential"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			if got := r.Header.Get(header); got != fixture {
				t.Errorf("initial request header = %q, want %q", got, fixture)
			}
			http.Redirect(w, r, "/asset", http.StatusFound)
		case "/asset":
			if _, present := r.Header[header]; present {
				t.Errorf("redirected request still carries %s", header)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(header, fixture)

	cfg := DefaultConfig()
	cfg.DownloadHTTPClient = server.Client()
	cfg.AllowedDownloadRedirectHosts = []string{req.URL.Hostname()}
	resp, err := buildDownloadClient(cfg).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("final status = %d, want %d", resp.StatusCode, http.StatusNoContent)
	}
}
