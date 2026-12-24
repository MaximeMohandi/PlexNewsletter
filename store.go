package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const journalMax = 200

type JournalEntry struct {
	At        time.Time `json:"at"`
	Text      string    `json:"text"`
	Simulated bool      `json:"simulated"`
	Failed    bool      `json:"failed"`
}

// State est tout ce que MediaHub retient entre deux démarrages.
// shortcut: un fichier JSON suffit à cette taille ; passer à SQLite si l'on veut un historique long.
type State struct {
	Secret     []byte               `json:"secret"`
	LastSlot   time.Time            `json:"lastSlot"`
	LastWeekly time.Time            `json:"lastWeekly"`
	Cursors    map[string]time.Time `json:"cursors"` // par source : tout ce qui précède a été annoncé
	Alerted    map[string]time.Time `json:"alerted"`
	Muted      map[string]time.Time `json:"muted"`
	Journal    []JournalEntry       `json:"journal"`
}

func loadState(dir string, now time.Time) (*State, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &State{}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Premier démarrage : l'existant est la référence, il n'est pas annoncé.
		s.LastSlot, s.LastWeekly = now, now
		s.Secret = make([]byte, 32)
		rand.Read(s.Secret)
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(raw, s); err != nil {
			return nil, err
		}
		if len(s.Secret) < 32 {
			return nil, errors.New("state.json : secret de session absent")
		}
	}
	if s.Cursors == nil {
		s.Cursors = map[string]time.Time{}
	}
	for _, src := range []string{"radarr", "sonarr", "seerr"} {
		if s.Cursors[src].IsZero() {
			s.Cursors[src] = now
		}
	}
	if s.Alerted == nil {
		s.Alerted = map[string]time.Time{}
	}
	if s.Muted == nil {
		s.Muted = map[string]time.Time{}
	}
	return s, s.save(dir)
}

func (s *State) save(dir string) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "state.json.tmp")
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "state.json"))
}

func (s *State) log(e JournalEntry) {
	s.Journal = append([]JournalEntry{e}, s.Journal...)
	if len(s.Journal) > journalMax {
		s.Journal = s.Journal[:journalMax]
	}
}
