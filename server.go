package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:web/dist
var webFiles embed.FS

const (
	cookieName = "mediahub"
	sessionTTL = 30 * 24 * time.Hour
)

type ServiceStatus struct {
	Name  string     `json:"name"`
	URL   string     `json:"url"`
	At    *time.Time `json:"at"`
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
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	lib := newLibrary(a.cfg, a.snap)
	b := Board{Now: now, DryRun: a.cfg.DryRun, Discord: a.cfg.Webhook != "", Storage: storage(a.snap), Cleanup: cleanup(a.snap),
		Cards: cards(a.cfg, a.snap, lib, a.state.Muted, now), Preview: []Section{}, Journal: append([]JournalEntry{}, a.state.Journal...)}
	for i, s := range []Service{a.cfg.Radarr, a.cfg.Sonarr, a.cfg.Seerr, a.cfg.Tautulli} {
		st := ServiceStatus{Name: s.Name, URL: s.PublicURL, Error: a.snap.Err[sources[i]]}
		if at := a.snap.At[s.Name]; !at.IsZero() {
			st.At = &at
		}
		b.Services = append(b.Services, st)
	}
	// Le fil regroupe par jour, sinon une saison étalée sur la semaine n'aurait qu'une ligne.
	days := map[string][]Import{}
	for _, im := range append(append([]Import{}, a.snap.Radarr.Imports...), a.snap.Sonarr.Imports...) {
		day := im.At.In(a.cfg.Loc).Format(time.DateOnly)
		days[day] = append(days[day], im)
	}
	b.Additions = []Addition{}
	for d := 0; d < 7; d++ {
		b.Additions = append(b.Additions, groupAdditions(days[now.In(a.cfg.Loc).AddDate(0, 0, -d).Format(time.DateOnly)], lib)...)
	}
	_, b.NextDigest = slot(a.cfg, now)
	b.Weekly = lastWeekly(a.cfg, b.NextDigest).After(a.state.LastWeekly)
	if d := buildDigest(a.cfg, a.snap, lib, b.Cards, a.state, now, b.Weekly); d.Sections != nil {
		b.Preview = d.Sections
	}
	return b
}

func (a *App) sign(expiry string) string {
	mac := hmac.New(sha256.New, a.state.Secret)
	mac.Write([]byte(expiry + "\x00" + a.cfg.Password)) // changer le mot de passe ferme les sessions
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	expiry, sig, _ := strings.Cut(c.Value, ".")
	unix, err := strconv.ParseInt(expiry, 10, 64)
	return err == nil && a.now().Unix() < unix && hmac.Equal([]byte(sig), []byte(a.sign(expiry)))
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
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(v) != nil {
		fail(w, http.StatusBadRequest, "requête invalide")
		return false
	}
	return true
}

func (a *App) handler() http.Handler {
	private := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !a.loggedIn(r) {
				fail(w, http.StatusUnauthorized, "connexion requise")
				return
			}
			h(w, r)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") })

	var attempts sync.Mutex
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Password string }
		if !readJSON(w, r, &in) {
			return
		}
		got, want := sha256.Sum256([]byte(in.Password)), sha256.Sum256([]byte(a.cfg.Password))
		if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			attempts.Lock() // un essai raté par seconde, tous clients confondus
			time.Sleep(time.Second)
			attempts.Unlock()
			fail(w, http.StatusUnauthorized, "Mot de passe incorrect")
			return
		}
		expiry := strconv.FormatInt(a.now().Add(sessionTTL).Unix(), 10)
		// Pas de Secure : l'accès prévu est en HTTP sur le réseau local ou WireGuard.
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: expiry + "." + a.sign(expiry), Path: "/",
			MaxAge: int(sessionTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteStrictMode})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/board", private(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, a.board()) }))
	mux.HandleFunc("POST /api/refresh", private(func(w http.ResponseWriter, r *http.Request) {
		a.refresh(context.WithoutCancel(r.Context()))
		writeJSON(w, 200, a.board())
	}))
	mux.HandleFunc("POST /api/act", private(func(w http.ResponseWriter, r *http.Request) {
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
	}))
	mux.HandleFunc("GET /poster/{source}/{id}", private(a.poster))

	dist, _ := fs.Sub(webFiles, "web/dist")
	mux.Handle("GET /", http.FileServerFS(dist))

	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	}))
}

var tmdbFile = regexp.MustCompile(`^[A-Za-z0-9_-]+\.(jpg|png)$`)

// poster relaie les affiches : le navigateur ne voit ni les clés ni les applications.
func (a *App) poster(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var resp *http.Response
	var err error
	if _, numErr := strconv.ParseUint(id, 10, 63); r.PathValue("source") != "tmdb" && numErr != nil {
		http.NotFound(w, r)
		return
	}
	switch r.PathValue("source") {
	case "radarr":
		resp, err = a.client.do(r.Context(), "GET", a.cfg.Radarr, "/api/v3/mediacover/"+id+"/poster-500.jpg", nil, nil)
	case "sonarr":
		resp, err = a.client.do(r.Context(), "GET", a.cfg.Sonarr, "/api/v3/mediacover/"+id+"/poster-500.jpg", nil, nil)
	case "tautulli":
		resp, err = a.client.do(r.Context(), "GET", a.cfg.Tautulli, "/api/v2", url.Values{"cmd": {"pms_image_proxy"}, "rating_key": {id}, "width": {"300"}, "height": {"450"}, "fallback": {"poster"}}, nil)
	case "tmdb":
		if !tmdbFile.MatchString(id) {
			http.NotFound(w, r)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), "GET", "https://image.tmdb.org/t/p/w500/"+id, nil)
		resp, err = a.client.http.Do(req)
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
