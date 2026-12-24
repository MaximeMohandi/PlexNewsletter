package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed all:web/dist
var webFiles embed.FS

type ServiceStatus struct {
	Name  string     `json:"name"`
	URL   string     `json:"url"`
	At    *time.Time `json:"at"`
	Unset bool       `json:"unset"`
	Error string     `json:"error,omitempty"`
}

type Board struct {
	Now        time.Time       `json:"now"`
	DryRun     bool            `json:"dryRun"`
	Discord    bool            `json:"discord"`
	Services   []ServiceStatus `json:"services"`
	Cards      []Card          `json:"cards"`
	Additions  []Addition      `json:"additions"`
	Storage    Storage         `json:"storage"`
	Cleanup    Cleanup         `json:"cleanup"`
	NextDigest time.Time       `json:"nextDigest"`
	Weekly     bool            `json:"weekly"`
	Preview    []Section       `json:"preview"`
	Journal    []JournalEntry  `json:"journal"`
}

func (a *App) board() Board {
	l := a.live.Load()
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	lib := newLibrary(l.cfg, a.snap)
	b := Board{Now: now, DryRun: l.cfg.DryRun, Discord: len(l.cfg.Webhooks) > 0, Storage: storage(a.snap), Cleanup: cleanup(a.snap),
		Cards: cards(l.cfg, a.snap, lib, a.state.Muted, now), Preview: []Section{}, Journal: append([]JournalEntry{}, a.state.Journal...)}
	for _, s := range l.cfg.services() {
		st := ServiceStatus{Name: s.Name, URL: s.URL, Unset: s.URL == "" || s.Key == "", Error: a.snap.Err[s.Name]}
		if at := a.snap.At[s.Name]; !at.IsZero() {
			st.At = &at
		}
		b.Services = append(b.Services, st)
	}
	// Le fil regroupe par jour, sinon une saison étalée sur la semaine n'aurait qu'une ligne.
	days := map[string][]Import{}
	for _, im := range append(append([]Import{}, a.snap.Radarr.Imports...), a.snap.Sonarr.Imports...) {
		day := im.At.In(l.cfg.Loc).Format(time.DateOnly)
		days[day] = append(days[day], im)
	}
	b.Additions = []Addition{}
	for d := 0; d < 7; d++ {
		b.Additions = append(b.Additions, groupAdditions(days[now.In(l.cfg.Loc).AddDate(0, 0, -d).Format(time.DateOnly)], lib)...)
	}
	_, b.NextDigest = slot(l.cfg, now)
	b.Weekly = lastWeekly(l.cfg, b.NextDigest).After(a.state.LastWeekly)
	if d := buildDigest(l.cfg, a.snap, lib, b.Cards, a.state, now, b.Weekly); d.Sections != nil {
		b.Preview = d.Sections
	}
	return b
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(v) != nil {
		fail(w, http.StatusBadRequest, "requête invalide")
		return false
	}
	return true
}

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })

	mux.HandleFunc("GET /api/board", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, a.board()) })
	mux.HandleFunc("POST /api/refresh", func(w http.ResponseWriter, r *http.Request) {
		a.refresh(context.WithoutCancel(r.Context()))
		writeJSON(w, 200, a.board())
	})
	mux.HandleFunc("POST /api/act", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Action, Key string }
		if !readJSON(w, r, &in) {
			return
		}
		simulated, err := a.act(context.WithoutCancel(r.Context()), in.Action, in.Key)
		if errors.Is(err, errUnknown) {
			fail(w, http.StatusConflict, err.Error())
			return
		} else if err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
		if !simulated && (in.Action == "approve" || in.Action == "decline") {
			a.refresh(context.WithoutCancel(r.Context()))
		}
		writeJSON(w, 200, map[string]any{"simulated": simulated, "board": a.board()})
	})
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, a.live.Load().cfg.settings())
	})
	mux.HandleFunc("POST /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var in Settings
		if !readJSON(w, r, &in) {
			return
		}
		if err := a.configure(context.WithoutCancel(r.Context()), in); err != nil {
			fail(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"settings": a.live.Load().cfg.settings(), "board": a.board()})
	})
	mux.HandleFunc("POST /api/webhooks/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		if err := a.testWebhook(r.Context(), r.PathValue("id")); err != nil {
			fail(w, http.StatusBadGateway, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /poster/{source}/{id}", a.poster)

	dist, _ := fs.Sub(webFiles, "web/dist")
	mux.Handle("GET /", http.FileServerFS(dist))

	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localHost(r.Host) {
			http.Error(w, "MediaHub ne répond que sur le réseau local", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	}))
}

// localHost refuse les noms de domaine publics. Sans mot de passe, un site malveillant pourrait
// sinon faire pointer son propre domaine vers cette machine et lire le dashboard.
func localHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return net.ParseIP(strings.Trim(host, "[]")) != nil || !strings.Contains(host, ".") || strings.HasSuffix(host, ".local")
}

var tmdbFile = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(jpg|png)$`)

// poster relaie les affiches : le navigateur ne voit ni les clés ni les applications.
func (a *App) poster(w http.ResponseWriter, r *http.Request) {
	id, l := r.PathValue("id"), a.live.Load()
	var resp *http.Response
	var err error
	if _, numErr := strconv.ParseUint(id, 10, 63); r.PathValue("source") != "tmdb" && numErr != nil {
		http.NotFound(w, r)
		return
	}
	switch r.PathValue("source") {
	case "radarr":
		resp, err = l.client.do(r.Context(), "GET", l.cfg.Radarr, "/api/v3/mediacover/"+id+"/poster-500.jpg", nil, nil)
	case "sonarr":
		resp, err = l.client.do(r.Context(), "GET", l.cfg.Sonarr, "/api/v3/mediacover/"+id+"/poster-500.jpg", nil, nil)
	case "tautulli":
		resp, err = l.client.do(r.Context(), "GET", l.cfg.Tautulli, "/api/v2", url.Values{"cmd": {"pms_image_proxy"}, "rating_key": {id}, "width": {"300"}, "height": {"450"}, "fallback": {"poster"}}, nil)
	case "tmdb":
		if !tmdbFile.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), "GET", "https://image.tmdb.org/t/p/w500/"+id, nil)
		resp, err = l.client.http.Do(req)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	kind, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	if resp.StatusCode != 200 || (kind != "image/jpeg" && kind != "image/png" && kind != "image/webp") {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=604800")
	io.Copy(w, io.LimitReader(resp.Body, 5<<20))
}
