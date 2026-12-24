package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	repeatAfter  = 30 * 24 * time.Hour
	sectionLimit = 10
)

type Section struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
	More  int      `json:"more"`
	color int
}

type Digest struct {
	Sections []Section `json:"sections"`
	keys     []string  // alertes à ne pas répéter
}

// slot donne le dernier créneau échu et le suivant.
func slot(cfg Config, now time.Time) (last, next time.Time) {
	now = now.In(cfg.Loc)
	for day := -1; day <= 1; day++ {
		for _, at := range []time.Duration{cfg.Morning, cfg.Evening} {
			t := time.Date(now.Year(), now.Month(), now.Day()+day, int(at.Hours()), int(at.Minutes())%60, 0, 0, cfg.Loc)
			if t.After(now) {
				return last, t
			}
			last = t
		}
	}
	return last, next
}

func lastWeekly(cfg Config, now time.Time) time.Time {
	now = now.In(cfg.Loc)
	for day := 0; ; day++ {
		t := time.Date(now.Year(), now.Month(), now.Day()-day, int(cfg.Evening.Hours()), int(cfg.Evening.Minutes())%60, 0, 0, cfg.Loc)
		if t.Weekday() == time.Sunday && !t.After(now) {
			return t
		}
	}
}

func buildDigest(cfg Config, s Snapshot, lib library, all []Card, st *State, now time.Time, weekly bool) Digest {
	var d Digest
	add := func(title string, color int, lines []string) {
		if len(lines) == 0 {
			return
		}
		sec := Section{Title: title, Lines: lines, color: color}
		if len(lines) > sectionLimit {
			sec.Lines, sec.More = lines[:sectionLimit], len(lines)-sectionLimit
		}
		d.Sections = append(d.Sections, sec)
	}

	if s.fresh("seerr") {
		var lines []string
		for _, r := range s.Requests {
			if r.CreatedAt.After(st.Cursors["seerr"]) {
				line := fmt.Sprintf("**%s**, par %s", escape(r.Info.Title), escape(r.RequestedBy.DisplayName))
				if r.Status == 1 {
					line += " (à valider)"
				}
				lines = append(lines, line)
			}
		}
		add("Nouvelles demandes", 0xF2A7B5, lines)
	}

	var imports []Import
	for src, a := range map[string]Arr{"radarr": s.Radarr, "sonarr": s.Sonarr} {
		if s.fresh(src) {
			for _, im := range a.Imports {
				if im.At.After(st.Cursors[src]) {
					imports = append(imports, im)
				}
			}
		}
	}
	var lines []string
	for _, a := range groupAdditions(imports, lib) {
		line := "**" + escape(a.Title) + "**"
		if a.Episodes != "" {
			line += " " + a.Episodes
		} else if a.Year > 0 {
			line += fmt.Sprintf(" (%d)", a.Year)
		}
		lines = append(lines, line)
	}
	add("Ajouts", 0xA9D8C2, lines)

	if !weekly {
		return d
	}
	alerts := func(group string) []Card {
		var out []Card
		for _, c := range all {
			if c.Group == group && !c.Muted && now.Sub(st.Alerted[c.Key]) > repeatAfter {
				out = append(out, c)
			}
		}
		return out
	}
	announce := func(title string, color int, list []Card, text func(Card) string) {
		var lines []string
		for i, c := range list {
			lines = append(lines, text(c))
			if i < sectionLimit {
				d.keys = append(d.keys, c.Key) // le reste passera les semaines suivantes
			}
		}
		add(title, color, lines)
	}
	if s.fresh("seerr") && s.fresh("radarr") && s.fresh("sonarr") {
		announce("Demandes en retard", 0xF6B26B, alerts("overdue"), func(c Card) string {
			return fmt.Sprintf("**%s**, %s : %s", escape(c.Title), plural(int(now.Sub(c.Since).Hours()/24), "jour", "jours"), c.Reason)
		})
	}
	if s.fresh("tautulli") {
		list := alerts("sleeping")
		sort.SliceStable(list, func(i, j int) bool { return list[i].Size > list[j].Size })
		announce("Médias endormis", 0x9DC3E6, list, func(c Card) string {
			line := fmt.Sprintf("**%s**, jamais lancé en %d jours", escape(c.Title), int(now.Sub(c.Since).Hours()/24))
			if c.Size > 0 {
				line += fmt.Sprintf(" (%.1f Go)", float64(c.Size)/1e9)
			}
			return line
		})
	}
	return d
}

// escape neutralise le Markdown Discord : titres et pseudos viennent de l'extérieur.
func escape(s string) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n++; n > 120 {
			b.WriteRune('…')
			break
		}
		if strings.ContainsRune("\\*_~`|>[]()#<", r) {
			b.WriteRune('\\')
		}
		if r == '\n' || r == '\r' {
			r = ' '
		}
		b.WriteRune(r)
	}
	return b.String()
}

func sendDigest(ctx context.Context, client *http.Client, webhook string, d Digest, weekly bool) error {
	type embed struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Color       int    `json:"color"`
	}
	var embeds []embed
	for _, s := range d.Sections {
		text := strings.Join(s.Lines, "\n")
		if s.More > 0 {
			text += "\n" + plural(s.More, "autre", "autres") + " dans le dashboard"
		}
		if r := []rune(text); len(r) > 1400 { // 4 sections restent sous la limite Discord de 6000
			text = string(r[:1399]) + "…"
		}
		embeds = append(embeds, embed{s.Title, text, s.color})
	}
	content := ""
	if weekly {
		content = "Le point de la semaine"
	}
	return postDiscord(ctx, client, webhook, map[string]any{"content": content, "embeds": embeds})
}

func postDiscord(ctx context.Context, client *http.Client, webhook string, message map[string]any) error {
	message["username"] = "MediaHub"
	message["allowed_mentions"] = map[string]any{"parse": []string{}}
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhook, bytes.NewReader(raw))
	if err != nil {
		return errors.New("webhook invalide")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("Discord injoignable") // l'erreur d'origine contient le webhook
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("Discord a répondu HTTP %d", resp.StatusCode)
	}
	return nil
}
