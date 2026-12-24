package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	Name, URL, Key, PublicURL string
}

type Config struct {
	Radarr, Sonarr, Seerr, Tautulli Service

	DryRun           bool
	Webhook          string
	Password         string
	Morning, Evening time.Duration // depuis minuit
	UnwatchedDays    int
	OverdueDays      int
	DataDir, Port    string
	Loc              *time.Location
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func loadConfig() (Config, error) {
	var errs []error
	service := func(name, port string) Service {
		up := strings.ToUpper(name)
		s := Service{Name: name, Key: env(up+"_API_KEY", "")}
		s.URL = strings.TrimRight(env(up+"_URL", "http://host.docker.internal:"+port), "/")
		s.PublicURL = strings.TrimRight(env(up+"_PUBLIC_URL", s.URL), "/")
		for _, raw := range []string{s.URL, s.PublicURL} {
			if u, err := url.Parse(raw); err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				errs = append(errs, fmt.Errorf("%s_URL invalide", up))
			}
		}
		return s
	}
	clock := func(key, def string) time.Duration {
		t, err := time.Parse("15:04", env(key, def))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s doit être au format HH:MM", key))
		}
		return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
	}
	days := func(key, def string) int {
		n, err := strconv.Atoi(env(key, def))
		if err != nil || n < 1 {
			errs = append(errs, fmt.Errorf("%s doit être un nombre de jours positif", key))
		}
		return n
	}

	c := Config{
		Radarr:   service("radarr", "7878"),
		Sonarr:   service("sonarr", "8989"),
		Seerr:    service("seerr", "5055"),
		Tautulli: service("tautulli", "8181"),
		// Seule la valeur exacte « false » autorise les écritures.
		DryRun:        env("DRY_RUN", "true") != "false",
		Webhook:       env("DISCORD_WEBHOOK_URL", ""),
		Password:      env("DASHBOARD_PASSWORD", ""),
		Morning:       clock("DIGEST_MORNING", "08:30"),
		Evening:       clock("DIGEST_EVENING", "19:00"),
		UnwatchedDays: days("UNWATCHED_DAYS", "30"),
		OverdueDays:   days("OVERDUE_DAYS", "1"),
		DataDir:       env("DATA_DIR", "data"),
		Port:          env("PORT", "8787"),
	}
	if c.Password == "" {
		errs = append(errs, errors.New("DASHBOARD_PASSWORD est obligatoire"))
	}
	if c.Morning >= c.Evening {
		errs = append(errs, errors.New("DIGEST_MORNING doit précéder DIGEST_EVENING"))
	}
	if c.Webhook != "" && !strings.HasPrefix(c.Webhook, "https://discord.com/api/webhooks/") {
		errs = append(errs, errors.New("DISCORD_WEBHOOK_URL doit commencer par https://discord.com/api/webhooks/"))
	}
	var err error
	if c.Loc, err = time.LoadLocation(env("TZ", "Europe/Paris")); err != nil {
		errs = append(errs, errors.New("TZ inconnu"))
	}
	return c, errors.Join(errs...)
}
