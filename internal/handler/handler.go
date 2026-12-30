package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/OM-PRAKASH-2301/url-shortener/internal/shortener"
	"github.com/OM-PRAKASH-2301/url-shortener/internal/store"
)

type Handler struct {
	store   store.Store
	baseURL string
}

func New(s store.Store, baseURL string) *Handler {
	return &Handler{store: s, baseURL: baseURL}
}

type shortenRequest struct {
	URL string `json:"url"`
}
type shortenResponse struct {
	ShortURL string `json:"short_url"`
}

func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	var req shortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	parsed, err := url.ParseRequestURI(req.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		http.Error(w, "invalid url: must be a valid http(s) URL", http.StatusBadRequest)
		return
	}
	id, err := h.store.NextID()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	code := shortener.Encode(id)
	if err := h.store.Save(code, req.URL); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, shortenResponse{ShortURL: h.baseURL + "/" + code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (h *Handler) Redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	longURL, err := h.store.Resolve(code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "short link not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	go func() {
		_ = h.store.IncrementClicks(code)
	}()

	http.Redirect(w, r, longURL, http.StatusFound)
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	stats, err := h.store.Stats(code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "short link not found", http.StatusNotFound)
			return
		}
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
