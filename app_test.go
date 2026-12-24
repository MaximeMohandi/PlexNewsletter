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
	now := sunday
	paris, _ := time.LoadLocation("Europe/Paris")
	a, err := newApp(t.TempDir(), paris, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	in := a.live.Load().cfg.settings()
	for i := range in.Services {
		in.Services[i].URL, in.Services[i].Key = srv.URL+"/"+in.Services[i].Name, fake.Key
	}
	in.DryRun = &dry
	if err := a.configure(context.Background(), in); err != nil {
		t.Fatal(err)
	}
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
	l := *a.live.Load()
	l.cfg.Webhooks = []Webhook{{Name: "salon", URL: hook.URL}}
	a.live.Store(&l)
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
	b, err := newApp(a.dir, a.live.Load().cfg.Loc, a.now)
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
	call := func(method, path, body, host, origin string) (int, string) {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		if host != "" {
			req.Host = host
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	for _, path := range []string{"/api/board", "/api/settings"} {
		if code, body := call("GET", path, "", "", ""); code != 200 || !json.Valid([]byte(body)) || strings.Contains(body, fake.Key) {
			t.Errorf("%s : %d, clé exposée : %t", path, code, strings.Contains(body, fake.Key))
		}
	}
	if code, _ := call("GET", "/poster/radarr/1", "", "", ""); code != 200 {
		t.Errorf("affiche : %d", code)
	}
	if code, _ := call("POST", "/api/act", `{"action":"mute","key":"sleeping:3"}`, "", "http://ailleurs.example"); code != 403 {
		t.Errorf("requête d'un autre site : %d", code)
	}
	for host, want := range map[string]int{"192.168.1.10:8787": 200, "serveur.local:8787": 200, "mediahub:8787": 200, "piege.example:8787": 403} {
		if code, _ := call("GET", "/api/board", "", host, ""); code != want {
			t.Errorf("%s : %d, attendu %d", host, code, want)
		}
	}
	if code, _ := call("POST", "/api/settings", `{}`, "", ""); code != 422 {
		t.Errorf("réglages vides : %d", code)
	}
}

func TestSettings(t *testing.T) {
	a, _, _ := setup(t, true)
	ctx, cfg := context.Background(), func() Config { return a.live.Load().cfg }
	hook := "https://discord.com/api/webhooks/123/abc_DEF-4"

	in := cfg().settings()
	in.Webhooks = []WebhookSettings{{Name: "Moi", URL: hook}, {URL: hook + "5"}}
	if err := a.configure(ctx, in); err != nil {
		t.Fatal(err)
	}
	if cfg().Radarr.Key != fake.Key || len(cfg().Webhooks) != 2 || cfg().Webhooks[1].Name != "Discord" {
		t.Errorf("secret vide : l'ancien doit rester, obtenu %+v", cfg())
	}
	again := cfg().settings()
	again.Webhooks = again.Webhooks[:1]
	if raw, _ := json.Marshal(again); strings.Contains(string(raw), "abc_DEF") || strings.Contains(string(raw), fake.Key) {
		t.Error("un secret est renvoyé à l'interface")
	}
	if err := a.configure(ctx, again); err != nil || len(cfg().Webhooks) != 1 || cfg().Webhooks[0].URL != hook {
		t.Errorf("webhooks : %+v, %v", cfg().Webhooks, err)
	}
	reloaded, err := loadConfig(a.dir, cfg().Loc)
	if err != nil || reloaded.Radarr != cfg().Radarr || !reloaded.DryRun || len(reloaded.Webhooks) != 1 {
		t.Errorf("après redémarrage : %+v, %v", reloaded, err)
	}

	for name, change := range map[string]func(*Settings){
		"adresse changée sans clé": func(s *Settings) { s.Services[0].URL = "http://voleur.example" },
		"adresse invalide":         func(s *Settings) { s.Services[0].URL = "radarr"; s.Services[0].Key = "x" },
		"webhook étranger":         func(s *Settings) { s.Webhooks = []WebhookSettings{{URL: "https://voleur.example/api/webhooks/1/a"}} },
		"simulation absente":       func(s *Settings) { s.DryRun = nil },
		"horaires inversés":        func(s *Settings) { s.Morning = "20:00" },
		"délai nul":                func(s *Settings) { s.UnwatchedDays = 0 },
	} {
		bad := cfg().settings()
		change(&bad)
		if err := a.configure(ctx, bad); err == nil {
			t.Errorf("%s : accepté", name)
		}
	}
	if cfg().Radarr.Key != fake.Key || cfg().Morning != 8*time.Hour+30*time.Minute {
		t.Error("un refus a modifié les réglages")
	}
}

func TestMovingDigestTimeDoesNotSendAtOnce(t *testing.T) {
	a, _, now := setup(t, true)
	before := sunday.Add(-12 * time.Hour)
	a.state.LastSlot, a.state.LastWeekly = before, before
	in := a.live.Load().cfg.settings()
	in.Evening = "18:00" // il est 18 h 30
	if err := a.configure(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if err := a.digest(context.Background()); err != nil || !a.state.LastSlot.Equal(*now) {
		t.Errorf("résumé envoyé pour un horaire déjà passé : %v", a.state.LastSlot)
	}
}

func TestErrorsNeverLeakKeys(t *testing.T) {
	a, _, _ := setup(t, true)
	l := a.live.Load()
	s := l.cfg.Tautulli
	s.URL = "http://127.0.0.1:1"
	if err := l.client.get(context.Background(), s, "/api/v2", nil, nil); err == nil || strings.Contains(err.Error(), fake.Key) {
		t.Errorf("erreur : %v", err)
	}
}

func TestEscape(t *testing.T) {
	if got := escape("*WALL·E* [x](http://y)\n@everyone"); got != `\*WALL·E\* \[x\]\(http://y\) @everyone` {
		t.Error(got)
	}
}
