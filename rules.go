package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Snapshot réunit la dernière lecture réussie de chaque application.
type Snapshot struct {
	Radarr, Sonarr Arr
	Requests       []Request
	Plays          []Play
	At             map[string]time.Time // début de la dernière lecture réussie
	Err            map[string]string    // échec de la dernière lecture
}

func (s Snapshot) fresh(src string) bool { return !s.At[src].IsZero() && s.Err[src] == "" }

type Card struct {
	Key       string    `json:"key"`
	Group     string    `json:"group"` // pending | overdue | enroute | sleeping
	Kind      string    `json:"kind"`
	Title     string    `json:"title"`
	Year      int       `json:"year,omitempty"`
	Poster    string    `json:"poster,omitempty"`
	RequestID int       `json:"requestId,omitempty"`
	MediaID   int       `json:"mediaId,omitempty"`
	By        string    `json:"by,omitempty"`
	Since     time.Time `json:"since"`
	Reason    string    `json:"reason,omitempty"`
	Size      int64     `json:"size,omitempty"`
	Link      string    `json:"link,omitempty"`
	Muted     bool      `json:"muted"`
}

func normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

type library struct {
	cfg      Config
	external map[string]Media
	byID     map[string]Media
	byTitle  map[string][]Media
}

func ref(kind string, id int) string { return kind + ":" + strconv.Itoa(id) }

func newLibrary(cfg Config, s Snapshot) library {
	l := library{cfg, map[string]Media{}, map[string]Media{}, map[string][]Media{}}
	for _, list := range [][]Media{s.Radarr.Media, s.Sonarr.Media} {
		for _, m := range list {
			l.external[ref(m.Kind, m.ExternalID)] = m
			l.byID[ref(m.Kind, m.ID)] = m
			seen := map[string]bool{}
			for _, t := range m.Titles {
				if n := normalize(t); n != "" && !seen[n] {
					seen[n] = true
					l.byTitle[m.Kind+n] = append(l.byTitle[m.Kind+n], m)
				}
			}
		}
	}
	return l
}

// find rapproche un titre Plex d'un média. Plex et Radarr peuvent différer d'un an sur la sortie.
func (l library) find(kind, title string, year int) (Media, bool) {
	var near []Media
	for _, m := range l.byTitle[kind+normalize(title)] {
		if m.Year == year {
			return m, true
		}
		if year == 0 || max(m.Year-year, year-m.Year) == 1 {
			near = append(near, m)
		}
	}
	if len(near) == 1 {
		return near[0], true
	}
	return Media{}, false
}

func (l library) link(m Media) string {
	if m.Kind == "movie" {
		return l.cfg.Radarr.PublicURL + "/movie/" + m.Slug
	}
	return l.cfg.Sonarr.PublicURL + "/series/" + m.Slug
}

func poster(m Media) string {
	if m.Kind == "movie" {
		return fmt.Sprintf("/poster/radarr/%d", m.ID)
	}
	return fmt.Sprintf("/poster/sonarr/%d", m.ID)
}

func cards(cfg Config, s Snapshot, lib library, muted map[string]time.Time, now time.Time) []Card {
	out := []Card{}
	for _, r := range s.Requests {
		if c, ok := requestCard(cfg, s, lib, r, now); ok {
			out = append(out, c)
		}
	}
	limit := now.AddDate(0, 0, -cfg.UnwatchedDays)
	for _, p := range s.Plays {
		if p.Plays > 0 || !p.AddedAt.Before(limit) || p.AddedAt.Unix() <= 0 {
			continue
		}
		c := Card{Key: "sleeping:" + p.RatingKey, Group: "sleeping", Kind: p.Kind, Title: p.Title, Year: p.Year,
			Since: p.AddedAt, Poster: "/poster/tautulli/" + p.RatingKey}
		if m, ok := lib.find(p.Kind, p.Title, p.Year); ok {
			c.MediaID, c.Size, c.Link, c.Poster = m.ID, m.Size, lib.link(m), poster(m)
		}
		out = append(out, c)
	}
	for i := range out {
		_, out[i].Muted = muted[out[i].Key]
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}

// requestCard classe une demande ouverte ; ok est faux si elle n'appelle aucune attention.
func requestCard(cfg Config, s Snapshot, lib library, r Request, now time.Time) (Card, bool) {
	kind, app, src := "movie", "Radarr", "radarr"
	external := r.Media.TmdbID
	if r.Type == "tv" {
		kind, app, src, external = "series", "Sonarr", "sonarr", r.Media.TvdbID
	}
	if r.Status == 3 || r.Status == 5 || r.Media.Status >= 5 {
		return Card{}, false
	}
	c := Card{Key: ref("request", r.ID), Kind: kind, Title: r.Info.Title, RequestID: r.ID, By: r.RequestedBy.DisplayName,
		Since: r.CreatedAt, Link: fmt.Sprintf("%s/%s/%d", cfg.Seerr.PublicURL, r.Type, r.Media.TmdbID)}
	if len(r.Info.ReleaseDate) >= 4 {
		c.Year, _ = strconv.Atoi(r.Info.ReleaseDate[:4])
	}
	if strings.HasPrefix(r.Info.PosterPath, "/") {
		c.Poster = "/poster/tmdb" + r.Info.PosterPath
	}
	if r.Status == 1 {
		c.Group = "pending"
		return c, true
	}

	// L'approbation est la dernière modification d'une demande encore ouverte.
	c.Since = r.UpdatedAt
	late := now.Sub(r.UpdatedAt) > time.Duration(cfg.OverdueDays)*24*time.Hour
	classify := func(reason string) (Card, bool) {
		c.Group, c.Reason = "enroute", "Recherche en cours"
		if late {
			c.Group, c.Reason = "overdue", reason
		}
		return c, true
	}
	if r.Status == 4 {
		return classify("Seerr n'a pas pu la transmettre à " + app)
	}
	if s.At[src].IsZero() {
		return Card{}, false // sans Radarr ou Sonarr, impossible de juger
	}
	m, found := lib.external[ref(kind, external)]
	if !found {
		if released, err := time.Parse("2006-01-02", r.Info.ReleaseDate); err != nil || released.After(now) {
			c.Group, c.Reason = "enroute", "Pas encore sorti"
			return c, true
		}
		return classify("Absent de " + app)
	}
	c.MediaID, c.Link, c.Poster = m.ID, lib.link(m), poster(m)

	if kind == "movie" {
		switch {
		case m.HasFile:
			return Card{}, false
		case !m.Released:
			c.Group, c.Reason = "enroute", "Pas encore sorti"
			return c, true
		case !m.Monitored:
			return classify("Non suivi dans Radarr")
		}
		return classify("Sorti, aucun fichier trouvé")
	}

	missing, aired, settled, unfollowed := 0, 0, false, 0
	for _, rs := range r.Seasons {
		se := m.Seasons[rs.SeasonNumber]
		missing += se.Missing
		aired += se.Aired
		if rs.SeasonNumber > 0 && !se.Monitored && se.Aired == 0 && se.Total > 0 {
			unfollowed++
		}
		// Un épisode diffusé aujourd'hui a droit au même délai qu'une demande.
		if se.Missing == 1 && se.LastAiring.After(c.Since) {
			c.Since = se.LastAiring // c'est l'épisode qui est en retard, pas la demande
		}
		settled = settled || se.Missing > 1 || (se.Missing == 1 && now.Sub(se.LastAiring) > time.Duration(cfg.OverdueDays)*24*time.Hour)
	}
	switch {
	case aired == 0 && unfollowed > 0:
		c.MediaID = 0 // Sonarr ne cherche que les saisons suivies : le bouton serait sans effet
		return classify("Saison non suivie dans Sonarr")
	case aired == 0:
		c.Group, c.Reason = "enroute", "Pas encore diffusé"
		return c, true
	case missing == 0:
		return Card{}, false
	case !settled:
		c.Group, c.Reason = "enroute", "Dernier épisode tout juste diffusé"
		return c, true
	}
	return classify(fmt.Sprintf("%s sur %d", plural(missing, "épisode manquant", "épisodes manquants"), aired))
}

func plural(n int, one, many string) string {
	if n > 1 {
		return fmt.Sprintf("%d %s", n, many)
	}
	return fmt.Sprintf("%d %s", n, one)
}

type Addition struct {
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Year     int       `json:"year"`
	Episodes string    `json:"episodes,omitempty"`
	At       time.Time `json:"at"`
	Poster   string    `json:"poster"`
	Link     string    `json:"link"`
}

// groupAdditions rassemble les épisodes d'une même saison sur une ligne.
func groupAdditions(imports []Import, lib library) []Addition {
	type group struct {
		Addition
		season   int
		episodes map[int]bool
	}
	groups := map[string]*group{}
	for _, im := range imports {
		m, ok := lib.byID[ref(im.Kind, im.MediaID)]
		if !ok {
			continue // média retiré depuis
		}
		key := fmt.Sprintf("%s:%d:%d", im.Kind, im.MediaID, im.Season)
		g := groups[key]
		if g == nil {
			g = &group{Addition{Kind: im.Kind, Title: m.Title, Year: m.Year, Poster: poster(m), Link: lib.link(m)}, im.Season, map[int]bool{}}
			groups[key] = g
		}
		g.episodes[im.Episode] = true
		if im.At.After(g.At) {
			g.At = im.At
		}
	}
	out := []Addition{}
	for _, g := range groups {
		if g.Kind == "series" {
			g.Episodes = episodeRange(g.season, g.episodes)
		}
		out = append(out, g.Addition)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].At.Equal(out[j].At) {
			return out[i].At.After(out[j].At)
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func episodeRange(season int, set map[int]bool) string {
	lo, hi := 1<<30, 0
	for e := range set {
		lo, hi = min(lo, e), max(hi, e)
	}
	switch {
	case len(set) == 1:
		return fmt.Sprintf("S%02dE%02d", season, lo)
	case hi-lo+1 == len(set):
		return fmt.Sprintf("S%02dE%02d–%02d", season, lo, hi)
	}
	return fmt.Sprintf("S%02d, %d épisodes", season, len(set))
}

type Storage struct {
	Total  int64 `json:"total"`
	Free   int64 `json:"free"`
	Movies int64 `json:"movies"`
	Series int64 `json:"series"`
}

func storage(s Snapshot) Storage {
	var st Storage
	seen := map[int64]bool{}
	for _, d := range append(append([]Disk{}, s.Radarr.Disks...), s.Sonarr.Disks...) {
		// Radarr et Sonarr voient le même NAS sous deux chemins : la capacité totale l'identifie.
		if !seen[d.Total] {
			seen[d.Total] = true
			st.Total += d.Total
			st.Free += d.Free
		}
	}
	for _, m := range s.Radarr.Media {
		st.Movies += m.Size
	}
	for _, m := range s.Sonarr.Media {
		st.Series += m.Size
	}
	return st
}

// Cleanup est l'inventaire du Ménage. Aucun code de MediaHub ne supprime quoi que ce soit.
type Cleanup struct {
	Orphans []string `json:"orphans"`
	Ghosts  []string `json:"ghosts"`
}

func cleanup(s Snapshot) Cleanup {
	c := Cleanup{Orphans: []string{}, Ghosts: []string{}}
	for _, f := range append(append([]Folder{}, s.Radarr.Orphans...), s.Sonarr.Orphans...) {
		c.Orphans = append(c.Orphans, f.Name)
	}
	for _, m := range append(append([]Media{}, s.Radarr.Media...), s.Sonarr.Media...) {
		if !m.Monitored && !m.HasFile {
			c.Ghosts = append(c.Ghosts, m.Title)
		}
	}
	sort.Strings(c.Orphans)
	sort.Strings(c.Ghosts)
	return c
}
