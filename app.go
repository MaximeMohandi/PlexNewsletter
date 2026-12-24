package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

var sources = []string{"radarr", "sonarr", "seerr", "tautulli"}

// live est la configuration en cours et le client qui l'utilise, toujours remplacés ensemble.
type live struct {
	cfg    Config
	client *Client
}

type App struct {
	dir  string
	now  func() time.Time
	live atomic.Pointer[live]

	syncMu sync.Mutex // une seule lecture des applications à la fois
	mu     sync.Mutex // protège snap et state
	snap   Snapshot
	state  *State
}

func newApp(dir string, loc *time.Location, now func() time.Time) (*App, error) {
	st, err := loadState(dir, now())
	if err != nil {
		return nil, err
	}
	cfg, err := loadConfig(dir, loc)
	if err != nil {
		return nil, err
	}
	a := &App{dir: dir, now: now, state: st, snap: Snapshot{At: map[string]time.Time{}, Err: map[string]string{}}}
	a.live.Store(&live{cfg, newClient(cfg)})
	return a, nil
}

// configure enregistre de nouveaux réglages, puis relit les applications avec eux.
func (a *App) configure(ctx context.Context, in Settings) error {
	a.syncMu.Lock() // attend la fin d'une lecture faite avec les anciens réglages
	err := func() error {
		defer a.syncMu.Unlock()
		old := a.live.Load().cfg
		cfg, err := old.with(in)
		if err != nil {
			return err
		}
		if err := writeFile(a.dir, "config.json", cfg); err != nil {
			return errors.New("les réglages n'ont pas pu être enregistrés")
		}
		a.live.Store(&live{cfg, newClient(cfg)})
		for i, s := range cfg.services() {
			if s.URL != old.services()[i].URL {
				// Les données lues à une ancienne adresse ne valent plus rien.
				a.mu.Lock()
				a.snap = Snapshot{At: map[string]time.Time{}, Err: map[string]string{}}
				a.mu.Unlock()
				break
			}
		}
		if cfg.Morning != old.Morning || cfg.Evening != old.Evening {
			// Déplacer un horaire ne doit pas déclencher un résumé déjà passé.
			a.mu.Lock()
			defer a.mu.Unlock()
			a.state.LastSlot, a.state.LastWeekly = a.now(), a.now()
			return a.state.save(a.dir)
		}
		return nil
	}()
	if err == nil {
		a.refresh(ctx)
	}
	return err
}

func (a *App) testWebhook(ctx context.Context, id string) error {
	l := a.live.Load()
	for _, w := range l.cfg.Webhooks {
		if w.ID == id {
			return postDiscord(ctx, l.client.http, w.URL, map[string]any{"content": "MediaHub est branché. Les résumés arriveront ici."})
		}
	}
	return errors.New("webhook inconnu : enregistre d'abord les réglages")
}

// refresh relit chaque application. Celle qui échoue garde sa dernière lecture.
func (a *App) refresh(ctx context.Context) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	l := a.live.Load()
	start := a.now()
	var wg sync.WaitGroup
	read := func(src string, f func() (func(*Snapshot), error)) {
		wg.Go(func() {
			apply, err := f()
			a.mu.Lock()
			defer a.mu.Unlock()
			if err != nil {
				if a.snap.Err[src] != err.Error() {
					log.Printf("%s : %v", src, err)
				}
				a.snap.Err[src] = err.Error()
				return
			}
			apply(&a.snap)
			a.snap.At[src] = start
			delete(a.snap.Err, src)
		})
	}
	read("radarr", func() (func(*Snapshot), error) {
		v, err := l.client.arr(ctx, l.cfg.Radarr, start)
		return func(s *Snapshot) { s.Radarr = v }, err
	})
	read("sonarr", func() (func(*Snapshot), error) {
		v, err := l.client.arr(ctx, l.cfg.Sonarr, start)
		return func(s *Snapshot) { s.Sonarr = v }, err
	})
	read("seerr", func() (func(*Snapshot), error) {
		v, err := l.client.requests(ctx)
		return func(s *Snapshot) { s.Requests = v }, err
	})
	read("tautulli", func() (func(*Snapshot), error) {
		v, err := l.client.plays(ctx)
		return func(s *Snapshot) { s.Plays = v }, err
	})
	wg.Wait()
}

// digest envoie le résumé si un créneau est échu depuis le dernier.
func (a *App) digest(ctx context.Context) error {
	now, l := a.now(), a.live.Load()
	due, _ := slot(l.cfg, now)
	sunday := lastWeekly(l.cfg, now)
	a.mu.Lock()
	ready := due.After(a.state.LastSlot)
	weekly := sunday.After(a.state.LastWeekly)
	a.mu.Unlock()
	if !ready {
		return nil
	}
	a.refresh(ctx)

	a.mu.Lock()
	lib := newLibrary(l.cfg, a.snap)
	d := buildDigest(l.cfg, a.snap, lib, cards(l.cfg, a.snap, lib, a.state.Muted, now), a.state, now, weekly)
	cursors := map[string]time.Time{}
	for src := range a.state.Cursors {
		if a.snap.fresh(src) {
			cursors[src] = a.snap.At[src]
		}
	}
	a.mu.Unlock()

	sent, failures := 0, []JournalEntry{}
	if len(d.Sections) > 0 {
		var errs error
		for _, w := range l.cfg.Webhooks {
			if err := sendDigest(ctx, l.client.http, w.URL, d, weekly); err != nil {
				errs = errors.Join(errs, fmt.Errorf("%s : %w", w.Name, err))
				failures = append(failures, JournalEntry{At: now, Text: fmt.Sprintf("Résumé non reçu par %s (%v)", w.Name, err), Failed: true})
				continue
			}
			sent++
		}
		// Si aucun salon n'a rien reçu, on réessaie. Sinon, réessayer créerait des doublons.
		if errs != nil && sent == 0 {
			return errs
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.state.LastSlot = due
	if weekly {
		a.state.LastWeekly = sunday
	}
	for src, at := range cursors {
		a.state.Cursors[src] = at
	}
	for k, at := range a.state.Alerted {
		if now.Sub(at) > repeatAfter {
			delete(a.state.Alerted, k)
		}
	}
	for _, k := range d.keys {
		a.state.Alerted[k] = now
	}
	if n := len(d.Sections); n > 0 {
		a.state.log(JournalEntry{At: now, Text: "Résumé Discord : " + plural(n, "section", "sections"), Simulated: sent == 0})
	}
	for _, f := range failures {
		a.state.log(f)
	}
	return a.state.save(a.dir)
}

func (a *App) run(ctx context.Context) {
	a.refresh(ctx)
	lastRead, retry := a.now(), time.Time{}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		now := a.now()
		if now.Sub(lastRead) >= 10*time.Minute {
			a.refresh(ctx)
			lastRead = now
		}
		if now.After(retry) {
			if err := a.digest(ctx); err != nil {
				log.Printf("résumé : %v, nouvel essai dans 5 minutes", err)
				retry = now.Add(5 * time.Minute)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

var errUnknown = errors.New("élément introuvable, actualise la page")

// act exécute une action du dashboard et la consigne.
func (a *App) act(ctx context.Context, action, key string) (simulated bool, err error) {
	l := a.live.Load()
	a.mu.Lock()
	lib := newLibrary(l.cfg, a.snap)
	var card *Card
	for _, c := range cards(l.cfg, a.snap, lib, a.state.Muted, a.now()) {
		if c.Key == key {
			card = &c
			break
		}
	}
	a.mu.Unlock()
	if card == nil {
		return false, errUnknown
	}

	var text string
	switch action {
	case "mute", "unmute":
		a.mu.Lock()
		defer a.mu.Unlock()
		if action == "mute" {
			a.state.Muted[key] = a.now()
		} else {
			delete(a.state.Muted, key)
		}
		return false, a.state.save(a.dir)
	case "search":
		m, ok := lib.byID[ref(card.Kind, card.MediaID)]
		if !ok || card.Group != "overdue" {
			return false, errUnknown
		}
		text = "Recherche lancée : " + card.Title
		simulated, err = l.client.search(ctx, m)
	case "approve", "decline":
		if card.Group != "pending" {
			return false, errUnknown
		}
		text = map[string]string{"approve": "Demande approuvée : ", "decline": "Demande refusée : "}[action] + card.Title
		simulated, err = l.client.decide(ctx, card.RequestID, action == "approve")
	default:
		return false, errors.New("action inconnue")
	}
	entry := JournalEntry{At: a.now(), Text: text, Simulated: simulated}
	if err != nil {
		entry.Text, entry.Failed = fmt.Sprintf("Échec, %s (%v)", text, err), true
	}
	a.mu.Lock()
	a.state.log(entry)
	saveErr := a.state.save(a.dir)
	a.mu.Unlock()
	return simulated, errors.Join(err, saveErr)
}
