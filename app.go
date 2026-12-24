package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

var sources = []string{"radarr", "sonarr", "seerr", "tautulli"}

type App struct {
	cfg    Config
	client *Client
	now    func() time.Time

	syncMu sync.Mutex // une seule lecture des applications à la fois
	mu     sync.Mutex // protège snap et state
	snap   Snapshot
	state  *State
}

func newApp(cfg Config, now func() time.Time) (*App, error) {
	st, err := loadState(cfg.DataDir, now())
	if err != nil {
		return nil, err
	}
	return &App{cfg: cfg, client: newClient(cfg), now: now, state: st,
		snap: Snapshot{At: map[string]time.Time{}, Err: map[string]string{}}}, nil
}

// refresh relit chaque application. Celle qui échoue garde sa dernière lecture.
func (a *App) refresh(ctx context.Context) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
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
		v, err := a.client.arr(ctx, a.cfg.Radarr, start)
		return func(s *Snapshot) { s.Radarr = v }, err
	})
	read("sonarr", func() (func(*Snapshot), error) {
		v, err := a.client.arr(ctx, a.cfg.Sonarr, start)
		return func(s *Snapshot) { s.Sonarr = v }, err
	})
	read("seerr", func() (func(*Snapshot), error) {
		v, err := a.client.requests(ctx)
		return func(s *Snapshot) { s.Requests = v }, err
	})
	read("tautulli", func() (func(*Snapshot), error) {
		v, err := a.client.plays(ctx)
		return func(s *Snapshot) { s.Plays = v }, err
	})
	wg.Wait()
}

// digest envoie le résumé si un créneau est échu depuis le dernier.
func (a *App) digest(ctx context.Context) error {
	now := a.now()
	due, _ := slot(a.cfg, now)
	sunday := lastWeekly(a.cfg, now)
	a.mu.Lock()
	ready := due.After(a.state.LastSlot)
	weekly := sunday.After(a.state.LastWeekly)
	a.mu.Unlock()
	if !ready {
		return nil
	}
	a.refresh(ctx)

	a.mu.Lock()
	lib := newLibrary(a.cfg, a.snap)
	d := buildDigest(a.cfg, a.snap, lib, cards(a.cfg, a.snap, lib, a.state.Muted, now), a.state, now, weekly)
	cursors := map[string]time.Time{}
	for src := range a.state.Cursors {
		if a.snap.fresh(src) {
			cursors[src] = a.snap.At[src]
		}
	}
	a.mu.Unlock()

	if len(d.Sections) > 0 && a.cfg.Webhook != "" {
		if err := sendDiscord(ctx, a.client.http, a.cfg.Webhook, d, weekly); err != nil {
			return err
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
		a.state.log(JournalEntry{At: now, Text: "Résumé Discord : " + plural(n, "section", "sections"), Simulated: a.cfg.Webhook == ""})
	}
	return a.state.save(a.cfg.DataDir)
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
	a.mu.Lock()
	lib := newLibrary(a.cfg, a.snap)
	var card *Card
	for _, c := range cards(a.cfg, a.snap, lib, a.state.Muted, a.now()) {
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
		return false, a.state.save(a.cfg.DataDir)
	case "search":
		m, ok := lib.byID[ref(card.Kind, card.MediaID)]
		if !ok || card.Group != "overdue" {
			return false, errUnknown
		}
		text = "Recherche lancée : " + card.Title
		simulated, err = a.client.search(ctx, m)
	case "approve", "decline":
		if card.Group != "pending" {
			return false, errUnknown
		}
		text = map[string]string{"approve": "Demande approuvée : ", "decline": "Demande refusée : "}[action] + card.Title
		simulated, err = a.client.decide(ctx, card.RequestID, action == "approve")
	default:
		return false, errors.New("action inconnue")
	}
	entry := JournalEntry{At: a.now(), Text: text, Simulated: simulated}
	if err != nil {
		entry.Text, entry.Failed = fmt.Sprintf("Échec, %s (%v)", text, err), true
	}
	a.mu.Lock()
	a.state.log(entry)
	saveErr := a.state.save(a.cfg.DataDir)
	a.mu.Unlock()
	return simulated, errors.Join(err, saveErr)
}
