package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fastClient(url string) *Client {
	c := NewClient(url, "")
	c.client.RetryWaitMin, c.client.RetryWaitMax = time.Millisecond, time.Millisecond

	return c
}

func TestDo(t *testing.T) {
	tests := []struct {
		respond  func(w http.ResponseWriter, hit int32)
		send     func(c *Client) error
		name     string
		wantErr  string
		wantHits int32
	}{
		{
			name: "transient GET failures are retried",
			respond: func(w http.ResponseWriter, hit int32) {
				if hit < 3 {
					w.WriteHeader(http.StatusServiceUnavailable)

					return
				}

				w.WriteHeader(http.StatusOK)
			},
			send: func(c *Client) error {
				_, err := c.makeRequest(context.Background(), request{method: http.MethodGet, endpoint: "version"}, nil)

				return err
			},
			wantHits: 3,
		},
		{
			name: "failed writes are not replayed",
			respond: func(w http.ResponseWriter, _ int32) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(`{"title":"Internal Server Error","detail":"Failed to create library","status":500}`))
			},
			send: func(c *Client) error {
				_, err := c.makeRequest(context.Background(), request{method: http.MethodPost, endpoint: "admin/libraries", payload: []byte("x")}, nil)

				return err
			},
			wantErr:  "Failed to create library",
			wantHits: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var hits atomic.Int32

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				tt.respond(w, hits.Add(1))
			}))
			defer srv.Close()

			err := tt.send(fastClient(srv.URL))

			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			}

			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("err = %v, want the server's detail", err)
			}

			if hits.Load() != tt.wantHits {
				t.Fatalf("request sent %d times, want %d", hits.Load(), tt.wantHits)
			}
		})
	}
}

func TestMakeRequest(t *testing.T) {
	tests := []struct {
		name    string
		cancel  bool
		wantErr error
	}{
		{name: "timeout surfaces as deadline exceeded", wantErr: context.DeadlineExceeded},
		{name: "caller cancel surfaces as canceled", cancel: true, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			}))
			defer srv.Close()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tt.cancel {
				time.AfterFunc(20*time.Millisecond, cancel)
			}

			_, err := fastClient(srv.URL).makeRequest(ctx, request{method: http.MethodGet, endpoint: "version", timeout: 50 * time.Millisecond}, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if tt.cancel && errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("err = %v, a stop must not read as a timeout", err)
			}
		})
	}
}
