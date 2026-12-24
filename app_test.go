package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaximeMohandi/PlexNewsletter/internal/fake"
)

// Dimanche 20 décembre 2026, 18 h 30 à Paris.
var sunday = time.Date(2026, 12, 20, 17, 30, 0, 0, time.UTC)

func setup(t *testing.T, dry bool) (*App, *fake.Server, *time.Time) {
	t.Helper()
	apps := fake.New(sunday)
	srv := httptest.NewServer(apps)
	t.Cleanup(srv.Close)
	for _, s := range []string{"RADARR", "SONARR", "SEERR", "TAUTULLI"} {
		t.Setenv(s+"_URL", srv.URL+"/"+strings.ToLower(s))
		t.Setenv(s+"_API_KEY", fake.Key)
	}
	t.Setenv("DASHBOARD_PASSWORD", "secret")
	t.Setenv("DATA_DIR", t.TempDir())
	t.Setenv("DRY_RUN", map[bool]string{true: "", false: "false"}[dry])
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	now := sunday
	a, err := newApp(cfg, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	a.refresh(context.Background())
	return a, apps, &now
}

func TestCards(t *testing.T) {
	a, _, _ := setup(t, true)
	b := a.board()
	for _, s := range b.Services {
		if s.Error != "" {
			t.Errorf("%s : %s", s.Name, s.Error)
		}
	}
	got := map[string][]string{}
	for _, c := range b.Cards {
		got[c.Group] = append(got[c.Group], c.Title+"|"+c.Reason)
	}
	want := map[string][]string{
		"pending":  {"Close-Up|", "La Chimera|", "Scavengers Reign|"},
		"overdue":  {"Bleach|Saison non suivie dans Sonarr", "Flow|Absent de Radarr", "Le Cercle rouge|Sorti, aucun fichier trouvé", "Twin Peaks|3 épisodes manquants sur 8"},
		"enroute":  {"Dune: Part Three|Pas encore sorti", "Slow Horses|Dernier épisode tout juste diffusé", "The Odyssey|Pas encore sorti"},
		"sleeping": {"Barry Lyndon|", "Le Samouraï|", "Le Voyage de Chihiro|", "Paris, Texas|", "Playtime|", "Stalker|", "The Leftovers|", "Vacances 2019|"},
	}
	for g, titles := range want {
		slices.Sort(got[g])
		if !slices.Equal(got[g], titles) {
			t.Errorf("%s\n obtenu  %v\n attendu %v", g, got[g], titles)
		}
	}
	for _, c := range b.Cards {
		if c.Title == "Le Voyage de Chihiro" && c.MediaID != 2 {
			t.Error("le titre français doit retrouver Spirited Away dans Radarr")
		}
	}
	if b.Storage.Total != 7.9e12 {
		t.Errorf("le NAS vu par deux applications est compté deux fois : %d", b.Storage.Total)
	}
	if !slices.Equal(b.Cleanup.Orphans, []string{"Kaamelott backup", "Sans titre (1998)", "Vieux rips 2014"}) || !slices.Equal(b.Cleanup.Ghosts, []string{"Megalopolis"}) {
		t.Errorf("ménage : %+v", b.Cleanup)
	}
}

func TestAdditionsIgnoreUpgradesAndGroupEpisodes(t *testing.T) {
	a, _, _ := setup(t, true)
	var got []string
	for _, x := range a.board().Additions {
		got = append(got, strings.TrimSpace(x.Title+" "+x.Episodes))
	}
	want := []string{"Perfect Days", "Severance S02E01–06", "Slow Horses S05E05", "In the Mood for Love"}
	if !slices.Equal(got, want) {
		t.Errorf("obtenu %v, attendu %v", got, want)
	}
}

func TestDryRunNeverWrites(t *testing.T) {
	a, apps, _ := setup(t, true)
	for _, x := range [][2]string{{"search", "request:4"}, {"search", "request:6"}, {"approve", "request:1"}, {"decline", "request:2"}} {
		if sim, err := a.act(context.Background(), x[0], x[1]); err != nil || !sim {
			t.Errorf("%v : simulé=%t err=%v", x, sim, err)
		}
	}
	if w := apps.Written(); len(w) > 0 {
		t.Fatalf("écritures en simulation : %v", w)
	}
	if j := a.board().Journal; len(j) != 4 || !j[0].Simulated {
		t.Errorf("journal : %+v", j)
	}
}

func TestLiveActions(t *testing.T) {
	a, apps, _ := setup(t, false)
	for _, x := range [][2]string{{"search", "request:4"}, {"search", "request:6"}, {"approve", "request:1"}, {"decline", "request:2"}} {
		if sim, err := a.act(context.Background(), x[0], x[1]); err != nil || sim {
			t.Errorf("%v : simulé=%t err=%v", x, sim, err)
		}
	}
	want := []string{"POST /radarr/api/v3/command", "POST /sonarr/api/v3/command", "POST /seerr/api/v1/request/1/approve", "POST /seerr/api/v1/request/2/decline"}
	if got := apps.Written(); !slices.Equal(got, want) {
		t.Errorf("obtenu %v, attendu %v", got, want)
	}
	if _, err := a.act(context.Background(), "approve", "request:4"); err != errUnknown {
		t.Errorf("une demande déjà approuvée ne se valide plus : %v", err)
	}
}

func TestDigest(t *testing.T) {
	a, _, now := setup(t, true)
	var sent []string
	status := 500
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status == 204 {
			raw, _ := io.ReadAll(r.Body)
			sent = append(sent, string(raw))
		}
		w.WriteHeader(status)
	}))
	defer hook.Close()
	a.cfg.Webhook = hook.URL
	for src := range a.state.Cursors {
		a.state.Cursors[src] = sunday.Add(-12 * time.Hour)
	}
	run := func(at time.Time, wantErr bool) {
		t.Helper()
		*now = at
		if err := a.digest(context.Background()); (err != nil) != wantErr {
			t.Fatalf("erreur %v", err)
		}
	}

	run(sunday, false) // avant 19 h
	evening := sunday.Add(31 * time.Minute)
	run(evening, true) // Discord en panne : rien n'est perdu
	status = 204
	run(evening.Add(5*time.Minute), false)
	run(evening.Add(6*time.Minute), false) // pas de doublon
	if len(sent) != 1 {
		t.Fatalf("%d messages, attendu 1", len(sent))
	}
	for _, s := range []string{"La Chimera", "Scavengers Reign", "S02E01–06", "Perfect Days", "Demandes en retard", "Médias endormis", "Barry Lyndon"} {
		if !strings.Contains(sent[0], s) {
			t.Errorf("%q absent du résumé", s)
		}
	}
	if strings.Contains(sent[0], "Close-Up") {
		t.Error("une demande antérieure au dernier résumé est répétée")
	}
	run(evening.Add(14*time.Hour), false) // lundi matin : rien de neuf
	run(evening.Add(7*24*time.Hour), false)
	// Seul Slow Horses est devenu en retard entre-temps ; le reste ne se répète pas avant 30 jours.
	if len(sent) != 2 || !strings.Contains(sent[1], "Slow Horses**, 7 jours") || strings.Contains(sent[1], "Flow") || strings.Contains(sent[1], "endormis") {
		t.Errorf("deuxième dimanche : %v", sent[1:])
	}
}

func TestDigestKeepsNewsOfUnreachableApp(t *testing.T) {
	a, apps, now := setup(t, true)
	before := sunday.Add(-12 * time.Hour)
	for src := range a.state.Cursors {
		a.state.Cursors[src] = before
	}
	apps.SetDown("radarr", true)
	*now = sunday.Add(time.Hour)
	if err := a.digest(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !a.state.Cursors["radarr"].Equal(before) || a.state.Cursors["sonarr"].Equal(before) {
		t.Errorf("curseurs : %v", a.state.Cursors)
	}
	if b := a.board(); b.Services[0].Error == "" || b.Storage.Movies == 0 {
		t.Error("la panne doit être visible et la dernière lecture conservée")
	}
}

func TestMutePersists(t *testing.T) {
	a, _, _ := setup(t, true)
	if _, err := a.act(context.Background(), "mute", "sleeping:3"); err != nil {
		t.Fatal(err)
	}
	b, err := newApp(a.cfg, a.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.state.Muted["sleeping:3"]; !ok {
		t.Error("alerte masquée oubliée au redémarrage")
	}
}

func TestHTTPAccess(t *testing.T) {
	a, _, _ := setup(t, true)
	srv := httptest.NewServer(a.handler())
	defer srv.Close()
	call := func(method, path, body string, cookie *http.Cookie, origin string) *http.Response {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		return resp
	}
	for _, p := range [][2]string{{"GET", "/api/board"}, {"POST", "/api/act"}, {"POST", "/api/refresh"}, {"GET", "/poster/radarr/1"}} {
		if r := call(p[0], p[1], "{}", nil, ""); r.StatusCode != 401 {
			t.Errorf("%v sans session : %d", p, r.StatusCode)
		}
	}
	if r := call("POST", "/api/login", `{"password":"faux"}`, nil, ""); r.StatusCode != 401 {
		t.Errorf("mauvais mot de passe : %d", r.StatusCode)
	}
	r := call("POST", "/api/login", `{"password":"secret"}`, nil, "")
	if r.StatusCode != 204 || len(r.Cookies()) != 1 {
		t.Fatalf("connexion : %d", r.StatusCode)
	}
	c := r.Cookies()[0]
	r = call("GET", "/api/board", "", c, "")
	raw, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !json.Valid(raw) || strings.Contains(string(raw), fake.Key) {
		t.Errorf("dashboard : %d, clé exposée : %t", r.StatusCode, strings.Contains(string(raw), fake.Key))
	}
	if r := call("GET", "/poster/radarr/1", "", c, ""); r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/png" {
		t.Errorf("affiche : %d", r.StatusCode)
	}
	if r := call("POST", "/api/act", `{"action":"mute","key":"sleeping:3"}`, c, "http://ailleurs.example"); r.StatusCode != 403 {
		t.Errorf("requête d'un autre site : %d", r.StatusCode)
	}
	forged := &http.Cookie{Name: cookieName, Value: "9999999999." + strings.Repeat("0", 64)}
	if r := call("GET", "/api/board", "", forged, ""); r.StatusCode != 401 {
		t.Errorf("session forgée : %d", r.StatusCode)
	}
}

func TestErrorsNeverLeakKeys(t *testing.T) {
	a, _, _ := setup(t, true)
	s := a.cfg.Tautulli
	s.URL = "http://127.0.0.1:1"
	if err := a.client.get(context.Background(), s, "/api/v2", nil, nil); err == nil || strings.Contains(err.Error(), fake.Key) {
		t.Errorf("erreur : %v", err)
	}
}

func TestEscape(t *testing.T) {
	if got := escape("*WALL·E* [x](http://y)\n@everyone"); got != `\*WALL·E\* \[x\]\(http://y\) @everyone` {
		t.Error(got)
	}
}
