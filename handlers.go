package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	maxBodyBytes = 4 << 10
	maxURLLength = 2048
)

var (
	requestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "HTTP requests by handler and status code.",
		},
		[]string{"handler", "code"},
	)
	requestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration by handler.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"handler"},
	)
)

type createRequest struct {
	URL string `json:"url"`
}

type createResponse struct {
	Code string `json:"code"`
}

type api struct {
	store Store
}

func (a *api) register(mux *http.ServeMux) {
	mux.Handle("POST /api/links", instrument("create", a.create))
	mux.Handle("GET /{code}", instrument("redirect", a.redirect))
}

func instrument(name string, next http.HandlerFunc) http.Handler {
	labels := prometheus.Labels{"handler": name}
	return promhttp.InstrumentHandlerCounter(
		requestsTotal.MustCurryWith(labels),
		promhttp.InstrumentHandlerDuration(requestDuration.MustCurryWith(labels), next),
	)
}

func (a *api) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body is larger than 4 KiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "request body is not valid JSON", http.StatusBadRequest)
		return
	}

	if err := validateURL(req.URL); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	code, err := a.store.Create(r.Context(), req.URL)
	if err != nil {
		slog.ErrorContext(r.Context(), "create link", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(createResponse{Code: code}); err != nil {
		slog.WarnContext(r.Context(), "write response", "error", err)
	}
}

func (a *api) redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")

	target, err := a.store.Get(r.Context(), code)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "get link", "code", code, "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, target, http.StatusFound)
}

func validateURL(raw string) error {
	if len(raw) > maxURLLength {
		return errors.New("url is longer than 2048 characters")
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return errors.New("url is not valid")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("url scheme must be http or https")
	}
	if u.Host == "" {
		return errors.New("url has no host")
	}
	return nil
}
