package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Service struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Key  string `json:"key"`
}

type Webhook struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Config est réglée depuis l'interface et enregistrée dans config.json.
type Config struct {
	Radarr        Service       `json:"radarr"`
	Sonarr        Service       `json:"sonarr"`
	Seerr         Service       `json:"seerr"`
	Tautulli      Service       `json:"tautulli"`
	Webhooks      []Webhook     `json:"webhooks"`
	DryRun        bool          `json:"dryRun"`
	Morning       time.Duration `json:"morning"` // depuis minuit
	Evening       time.Duration `json:"evening"`
	UnwatchedDays int           `json:"unwatchedDays"`
	OverdueDays   int           `json:"overdueDays"`

	Loc *time.Location `json:"-"`
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func (c *Config) services() []*Service {
	return []*Service{&c.Radarr, &c.Sonarr, &c.Seerr, &c.Tautulli}
}

func loadConfig(dir string, loc *time.Location) (Config, error) {
	c := Config{DryRun: true, Morning: 8*time.Hour + 30*time.Minute, Evening: 19 * time.Hour, UnwatchedDays: 30, OverdueDays: 1}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err == nil {
		err = json.Unmarshal(raw, &c)
	} else if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	for i, s := range c.services() {
		s.Name = sources[i]
	}
	c.Loc = loc
	return c, err
}

// Settings est la vue de la configuration échangée avec l'interface.
// En lecture, les clés et les webhooks n'y figurent jamais. En écriture, un secret vide garde l'ancien.
type Settings struct {
	Services      []ServiceSettings `json:"services"`
	Webhooks      []WebhookSettings `json:"webhooks"`
	DryRun        *bool             `json:"dryRun"`
	Morning       string            `json:"morning"`
	Evening       string            `json:"evening"`
	UnwatchedDays int               `json:"unwatchedDays"`
	OverdueDays   int               `json:"overdueDays"`
}

type ServiceSettings struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Key    string `json:"key,omitempty"`
	HasKey bool   `json:"hasKey"`
}

type WebhookSettings struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

func clock(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d.Hours()), int(d.Minutes())%60)
}

func (c Config) settings() Settings {
	out := Settings{Webhooks: []WebhookSettings{}, DryRun: &c.DryRun, Morning: clock(c.Morning), Evening: clock(c.Evening),
		UnwatchedDays: c.UnwatchedDays, OverdueDays: c.OverdueDays}
	for _, s := range c.services() {
		out.Services = append(out.Services, ServiceSettings{Name: s.Name, URL: s.URL, HasKey: s.Key != ""})
	}
	for _, w := range c.Webhooks {
		out.Webhooks = append(out.Webhooks, WebhookSettings{ID: w.ID, Name: w.Name})
	}
	return out
}

var webhookURL = regexp.MustCompile(`^https://(ptb\.|canary\.)?discord(app)?\.com/api/webhooks/\d+/[\w-]+$`)

// with applique des réglages reçus de l'interface, ou explique pourquoi c'est impossible.
func (c Config) with(in Settings) (Config, error) {
	received := map[string]ServiceSettings{}
	for _, s := range in.Services {
		received[s.Name] = s
	}
	for _, s := range c.services() {
		r, ok := received[s.Name]
		if !ok {
			return c, errors.New("réglages incomplets")
		}
		label := strings.ToUpper(s.Name[:1]) + s.Name[1:]
		addr, key := strings.TrimRight(strings.TrimSpace(r.URL), "/"), strings.TrimSpace(r.Key)
		if addr == "" {
			s.URL, s.Key = "", ""
			continue
		}
		u, err := url.Parse(addr)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return c, fmt.Errorf("%s : l'adresse doit ressembler à http://192.168.1.10:7878", label)
		}
		if key == "" && s.Key != "" && addr != s.URL {
			// Sinon il suffirait de changer l'adresse pour se faire envoyer la clé.
			return c, fmt.Errorf("%s : l'adresse change, saisis de nouveau la clé API", label)
		}
		s.URL = addr
		if key != "" {
			s.Key = key
		}
	}

	known := map[string]Webhook{}
	for _, w := range c.Webhooks {
		known[w.ID] = w
	}
	c.Webhooks = nil
	for _, r := range in.Webhooks {
		w := known[r.ID]
		if w.ID == "" {
			w.ID = rand.Text()
		}
		w.Name = strings.TrimSpace(r.Name)
		if w.Name == "" {
			w.Name = "Discord"
		}
		if u := strings.TrimSpace(r.URL); u != "" {
			w.URL = u
		}
		if !webhookURL.MatchString(w.URL) {
			return c, fmt.Errorf("Webhook « %s » : colle l'adresse complète donnée par Discord", w.Name)
		}
		c.Webhooks = append(c.Webhooks, w)
	}

	if in.DryRun == nil {
		return c, errors.New("réglages incomplets")
	}
	c.DryRun = *in.DryRun
	morning, err1 := time.Parse("15:04", in.Morning)
	evening, err2 := time.Parse("15:04", in.Evening)
	if err1 != nil || err2 != nil || !morning.Before(evening) {
		return c, errors.New("Le résumé du matin doit précéder celui du soir")
	}
	midnight, _ := time.Parse("15:04", "00:00")
	c.Morning, c.Evening = morning.Sub(midnight), evening.Sub(midnight)
	if min(in.UnwatchedDays, in.OverdueDays) < 1 || max(in.UnwatchedDays, in.OverdueDays) > 3650 {
		return c, errors.New("Les délais vont de 1 à 3650 jours")
	}
	c.UnwatchedDays, c.OverdueDays = in.UnwatchedDays, in.OverdueDays
	return c, nil
}
