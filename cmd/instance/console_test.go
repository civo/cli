package instance

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseConsoleURI(t *testing.T) {
	tests := []struct {
		name    string
		uri     string
		wantErr bool
	}{
		{name: "https", uri: "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify"},
		{name: "http", uri: "http://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify", wantErr: true},
		{name: "no scheme", uri: "vnc.lon1.civo.com/abc/vnc.html", wantErr: true},
		{name: "no host", uri: "https:///abc/vnc.html", wantErr: true},
		{name: "other scheme", uri: "file:///etc/passwd", wantErr: true},
		{name: "empty", uri: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseConsoleURI(tt.uri)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseConsoleURI(%q) error = %v, wantErr %v", tt.uri, err, tt.wantErr)
			}
		})
	}
}

func TestWithToken(t *testing.T) {
	tests := []struct {
		name  string
		uri   string
		token string
		want  string
	}{
		{
			name:  "keeps existing query as-is",
			uri:   "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify",
			token: "jwt",
			want:  "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify&token=jwt",
		},
		{
			name:  "no existing query",
			uri:   "https://vnc.lon1.civo.com/abc/vnc.html",
			token: "jwt",
			want:  "https://vnc.lon1.civo.com/abc/vnc.html?token=jwt",
		},
		{
			name:  "escapes token",
			uri:   "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify",
			token: "a+b&c=d",
			want:  "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify&token=a%2Bb%26c%3Dd",
		},
		{
			name:  "token goes before fragment",
			uri:   "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify#top",
			token: "jwt",
			want:  "https://vnc.lon1.civo.com/abc/vnc.html?path=abc/websockify&token=jwt#top",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := parseConsoleURI(tt.uri)
			if err != nil {
				t.Fatal(err)
			}
			if got := withToken(*u, tt.token); got != tt.want {
				t.Errorf("withToken() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEndpointReadySendsTokenAsHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("token") {
			t.Errorf("token leaked into the query string: %s", r.URL)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer jwt" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if !endpointReady(srv.URL+"/abc/vnc.html?path=abc/websockify", "jwt") {
		t.Error("endpointReady() = false with a valid token, want true")
	}
	if endpointReady(srv.URL+"/abc/vnc.html", "wrong") {
		t.Error("endpointReady() = true with an invalid token, want false")
	}
}
