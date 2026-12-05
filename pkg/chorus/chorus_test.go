package chorus

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSearch(t *testing.T) {
	tests := []struct {
		name     string
		request  SearchRequest
		wantPath string
		wantBody string
	}{
		{name: "Free text", request: SearchRequest{Search: "song"}, wantPath: "/search", wantBody: `"search":"song"`},
		{name: "Advanced", request: SearchRequest{Artist: SearchValue{Value: "Slayer", Exact: true}}, wantPath: "/search/advanced", wantBody: `"artist":{"value":"Slayer","exact":true,"exclude":false}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var path, sent string

			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				body, _ := io.ReadAll(r.Body)
				path, sent = r.URL.Path, string(body)

				// The same chart twice, as Chorus returns across a page boundary.
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"ordering":1},{"ordering":1}],"found":2}`)), Header: http.Header{}}, nil
			})}

			res, err := Search(context.Background(), client, tt.request)
			if err != nil {
				t.Fatal(err)
			}

			if path != tt.wantPath || !strings.Contains(sent, tt.wantBody) {
				t.Errorf("sent %s %s, want %s containing %s", path, sent, tt.wantPath, tt.wantBody)
			}

			if len(res.Data) != 1 {
				t.Errorf("got %d songs, want the repeat dropped", len(res.Data))
			}
		})
	}
}
