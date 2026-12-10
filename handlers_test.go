package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

const testCode = "Ab3xY9q"

var errDatabase = errors.New("database is down")

type fakeStore struct {
	links map[string]string
	err   error
}

func (f *fakeStore) Create(_ context.Context, target string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.links[testCode] = target
	return testCode, nil
}

func (f *fakeStore) Get(_ context.Context, code string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	target, ok := f.links[code]
	if !ok {
		return "", ErrNotFound
	}
	return target, nil
}

func newTestMux(store Store) *http.ServeMux {
	mux := http.NewServeMux()
	(&api{store: store}).register(mux)
	return mux
}

func TestCreate(t *testing.T) {
	const prefix = "https://example.com/"
	longest := prefix + strings.Repeat("a", maxURLLength-len(prefix))

	tests := []struct {
		name       string
		body       string
		storeErr   error
		wantStatus int
	}{
		{"https url", `{"url": "https://example.com/a"}`, nil, http.StatusCreated},
		{"http url", `{"url": "http://example.com/a"}`, nil, http.StatusCreated},
		{"url of 2048 characters", `{"url": "` + longest + `"}`, nil, http.StatusCreated},
		{"url over 2048 characters", `{"url": "` + longest + `a"}`, nil, http.StatusBadRequest},
		{"bad json", `{"url": `, nil, http.StatusBadRequest},
		{"empty body", ``, nil, http.StatusBadRequest},
		{"empty url", `{"url": ""}`, nil, http.StatusBadRequest},
		{"ftp scheme", `{"url": "ftp://example.com/a"}`, nil, http.StatusBadRequest},
		{"relative url", `{"url": "/a"}`, nil, http.StatusBadRequest},
		{"no host", `{"url": "https:///a"}`, nil, http.StatusBadRequest},
		{"body over 4 KiB", `{"url": "` + prefix + strings.Repeat("a", maxBodyBytes) + `"}`, nil, http.StatusRequestEntityTooLarge},
		{"database error", `{"url": "https://example.com/a"}`, errDatabase, http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{links: map[string]string{}, err: tc.storeErr}
			req := httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()

			newTestMux(store).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body %q", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantStatus != http.StatusCreated {
				return
			}

			if got := rec.Header().Get("Content-Type"); got != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got)
			}
			var resp createResponse
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp.Code != testCode {
				t.Errorf("code = %q, want %q", resp.Code, testCode)
			}
		})
	}
}

func TestRedirect(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		storeErr     error
		wantStatus   int
		wantLocation string
	}{
		{"known code", "/" + testCode, nil, http.StatusFound, "https://example.com/a"},
		{"unknown code", "/zzzzzzz", nil, http.StatusNotFound, ""},
		{"database error", "/" + testCode, errDatabase, http.StatusInternalServerError, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{
				links: map[string]string{testCode: "https://example.com/a"},
				err:   tc.storeErr,
			}
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			newTestMux(store).ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tc.wantLocation {
				t.Errorf("Location = %q, want %q", got, tc.wantLocation)
			}
		})
	}
}

func TestMetricsCountRequests(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		storeErr error
		handler  string
		code     string
	}{
		{"create", http.MethodPost, "/api/links", `{"url": "https://example.com/a"}`, nil, "create", "201"},
		{"redirect not found", http.MethodGet, "/zzzzzzz", "", nil, "redirect", "404"},
		{"redirect database error", http.MethodGet, "/" + testCode, "", errDatabase, "redirect", "500"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			counter := requestsTotal.WithLabelValues(tc.handler, tc.code)
			before := testutil.ToFloat64(counter)

			store := &fakeStore{links: map[string]string{}, err: tc.storeErr}
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			newTestMux(store).ServeHTTP(httptest.NewRecorder(), req)

			if got := testutil.ToFloat64(counter); got != before+1 {
				t.Errorf("http_requests_total{handler=%q, code=%q} = %v, want %v", tc.handler, tc.code, got, before+1)
			}
		})
	}
}
