package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const historyWindow = 8 * 24 * time.Hour

var errUnset = errors.New("à brancher dans les réglages")

type Client struct {
	cfg    Config
	http   *http.Client
	mu     sync.Mutex
	titles map[string]seerrTitle // fiches Seerr des médias absents de Radarr et Sonarr
	plexAt time.Time             // dernière relecture de Plex demandée à Tautulli
}

func newClient(cfg Config) *Client {
	return &Client{cfg: cfg, titles: map[string]seerrTitle{}, http: &http.Client{
		Timeout: 45 * time.Second,
		// Une redirection mène à une page de connexion : c'est une erreur, et la clé ne doit pas suivre.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) do(ctx context.Context, method string, s Service, path string, q url.Values, body any) (*http.Response, error) {
	if s.URL == "" || s.Key == "" {
		return nil, errUnset
	}
	if q == nil {
		q = url.Values{}
	}
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(raw)
	}
	if s.Name == "tautulli" {
		q.Set("apikey", s.Key)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.URL+path+"?"+q.Encode(), payload)
	if err != nil {
		return nil, errors.New("adresse invalide")
	}
	if s.Name != "tautulli" {
		req.Header.Set("X-Api-Key", s.Key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// url.Error contient l'adresse complète, donc la clé Tautulli.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("injoignable : %w", err)
	}
	if resp.StatusCode/100 != 2 {
		resp.Body.Close()
		switch {
		case resp.StatusCode == 401 || resp.StatusCode == 403:
			return nil, errors.New("clé API refusée")
		case resp.StatusCode/100 == 3:
			return nil, errors.New("redirection inattendue : vérifier l'adresse")
		}
		return nil, fmt.Errorf("réponse HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func (c *Client) get(ctx context.Context, s Service, path string, q url.Values, out any) error {
	resp, err := c.do(ctx, http.MethodGet, s, path, q, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return errors.New("réponse illisible")
	}
	return nil
}

// write est l'unique passage vers une modification des applications.
// En simulation, rien ne sort d'ici.
func (c *Client) write(ctx context.Context, s Service, path string, body any) (simulated bool, err error) {
	if c.cfg.DryRun {
		return true, nil
	}
	resp, err := c.do(ctx, http.MethodPost, s, path, nil, body)
	if err != nil {
		return false, err
	}
	return false, resp.Body.Close()
}

func (c *Client) search(ctx context.Context, m Media) (bool, error) {
	if m.Kind == "movie" {
		return c.write(ctx, c.cfg.Radarr, "/api/v3/command", map[string]any{"name": "MoviesSearch", "movieIds": []int{m.ID}})
	}
	return c.write(ctx, c.cfg.Sonarr, "/api/v3/command", map[string]any{"name": "SeriesSearch", "seriesId": m.ID})
}

func (c *Client) decide(ctx context.Context, requestID int, approve bool) (bool, error) {
	verb := "decline"
	if approve {
		verb = "approve"
	}
	return c.write(ctx, c.cfg.Seerr, fmt.Sprintf("/api/v1/request/%d/%s", requestID, verb), nil)
}

// --- Radarr et Sonarr ---

type Media struct {
	Kind       string // movie | series
	ID         int
	Title      string
	Titles     []string // toutes les langues, pour le rapprochement avec Plex
	Year       int
	ExternalID int // TMDB pour un film, TVDB pour une série
	Slug       string
	Size       int64
	Monitored  bool
	HasFile    bool
	Released   bool
	Seasons    map[int]Season
}

type Season struct {
	Monitored  bool
	Total      int
	Missing    int
	Aired      int
	LastAiring time.Time
}

// Import est un fichier entré dans la bibliothèque.
type Import struct {
	Kind            string
	MediaID         int
	Season, Episode int
	At              time.Time
}

type Folder struct {
	Name string
	Kind string
}

type Disk struct {
	Total, Free int64
}

type Arr struct {
	Media   []Media
	Imports []Import
	Orphans []Folder
	Disks   []Disk
}

type arrItem struct {
	ID              int    `json:"id"`
	Title           string `json:"title"`
	OriginalTitle   string `json:"originalTitle"`
	AlternateTitles []struct {
		Title string `json:"title"`
	} `json:"alternateTitles"`
	Year        int    `json:"year"`
	TmdbID      int    `json:"tmdbId"`
	TvdbID      int    `json:"tvdbId"`
	TitleSlug   string `json:"titleSlug"`
	Monitored   bool   `json:"monitored"`
	HasFile     bool   `json:"hasFile"`
	IsAvailable bool   `json:"isAvailable"`
	Status      string `json:"status"`
	SizeOnDisk  int64  `json:"sizeOnDisk"`
	Statistics  struct {
		SizeOnDisk       int64 `json:"sizeOnDisk"`
		EpisodeFileCount int   `json:"episodeFileCount"`
	} `json:"statistics"`
	Seasons []struct {
		SeasonNumber int  `json:"seasonNumber"`
		Monitored    bool `json:"monitored"`
		Statistics   struct {
			TotalEpisodeCount int       `json:"totalEpisodeCount"`
			EpisodeFileCount  int       `json:"episodeFileCount"`
			EpisodeCount      int       `json:"episodeCount"` // épisodes diffusés et suivis
			PreviousAiring    time.Time `json:"previousAiring"`
		} `json:"statistics"`
	} `json:"seasons"`
}

type arrEvent struct {
	MovieID   int       `json:"movieId"`
	EpisodeID int       `json:"episodeId"`
	SeriesID  int       `json:"seriesId"`
	EventType string    `json:"eventType"`
	Date      time.Time `json:"date"`
	Data      struct {
		Reason string `json:"reason"`
	} `json:"data"`
	Episode struct {
		SeasonNumber  int `json:"seasonNumber"`
		EpisodeNumber int `json:"episodeNumber"`
	} `json:"episode"`
}

func (c *Client) arr(ctx context.Context, s Service, now time.Time) (Arr, error) {
	kind, listPath, include := "movie", "/api/v3/movie", "includeMovie"
	if s.Name == "sonarr" {
		kind, listPath, include = "series", "/api/v3/series", "includeEpisode"
	}
	var out Arr

	var items []arrItem
	if err := c.get(ctx, s, listPath, nil, &items); err != nil {
		return out, err
	}
	for _, it := range items {
		m := Media{Kind: kind, ID: it.ID, Title: it.Title, Titles: []string{it.Title, it.OriginalTitle}, Year: it.Year,
			ExternalID: it.TmdbID, Slug: it.TitleSlug, Size: it.SizeOnDisk, Monitored: it.Monitored,
			// isAvailable suit un réglage de Radarr et peut être vrai pour un film seulement annoncé.
			HasFile: it.HasFile, Released: it.IsAvailable && it.Status == "released"}
		for _, a := range it.AlternateTitles {
			m.Titles = append(m.Titles, a.Title)
		}
		if kind == "series" {
			m.ExternalID, m.Size = it.TvdbID, it.Statistics.SizeOnDisk
			m.HasFile = it.Statistics.EpisodeFileCount > 0
			m.Seasons = map[int]Season{}
			for _, se := range it.Seasons {
				st := se.Statistics
				m.Seasons[se.SeasonNumber] = Season{Monitored: se.Monitored, Total: st.TotalEpisodeCount, Missing: max(0, st.EpisodeCount-st.EpisodeFileCount), Aired: st.EpisodeCount, LastAiring: st.PreviousAiring}
			}
		}
		out.Media = append(out.Media, m)
	}

	var events []arrEvent
	q := url.Values{"date": {now.Add(-historyWindow).UTC().Format(time.RFC3339)}, include: {"true"}}
	if err := c.get(ctx, s, "/api/v3/history/since", q, &events); err != nil {
		return out, fmt.Errorf("historique : %w", err)
	}
	out.Imports = additions(kind, events)

	var roots []struct {
		Path            string `json:"path"`
		UnmappedFolders []struct {
			Name string `json:"name"`
		} `json:"unmappedFolders"`
	}
	if err := c.get(ctx, s, "/api/v3/rootfolder", nil, &roots); err != nil {
		return out, fmt.Errorf("dossiers : %w", err)
	}
	var disks []struct {
		Path       string `json:"path"`
		FreeSpace  int64  `json:"freeSpace"`
		TotalSpace int64  `json:"totalSpace"`
	}
	if err := c.get(ctx, s, "/api/v3/diskspace", nil, &disks); err != nil {
		return out, fmt.Errorf("espace disque : %w", err)
	}
	for _, r := range roots {
		for _, f := range r.UnmappedFolders {
			// @eaDir et #recycle sont des dossiers système Synology.
			if !strings.ContainsAny(f.Name[:min(1, len(f.Name))], "@#.") {
				out.Orphans = append(out.Orphans, Folder{Name: f.Name, Kind: kind})
			}
		}
		best := -1
		for i, d := range disks {
			prefix := strings.TrimRight(d.Path, "/") + "/"
			if strings.HasPrefix(strings.TrimRight(r.Path, "/")+"/", prefix) && (best < 0 || len(d.Path) > len(disks[best].Path)) {
				best = i
			}
		}
		if best >= 0 {
			out.Disks = append(out.Disks, Disk{Total: disks[best].TotalSpace, Free: disks[best].FreeSpace})
		}
	}
	return out, nil
}

// additions retient les entrées en bibliothèque et écarte les remplacements de fichiers.
func additions(kind string, events []arrEvent) []Import {
	id := func(e arrEvent) int {
		if kind == "movie" {
			return e.MovieID
		}
		return e.EpisodeID
	}
	upgrades := map[int][]time.Time{}
	for _, e := range events {
		if strings.HasSuffix(e.EventType, "FileDeleted") && strings.EqualFold(e.Data.Reason, "upgrade") {
			upgrades[id(e)] = append(upgrades[id(e)], e.Date)
		}
	}
	var out []Import
next:
	for _, e := range events {
		if e.EventType != "downloadFolderImported" {
			continue
		}
		for _, at := range upgrades[id(e)] {
			if e.Date.Sub(at).Abs() < 5*time.Minute {
				continue next
			}
		}
		im := Import{Kind: kind, MediaID: e.MovieID, At: e.Date}
		if kind == "series" {
			im.MediaID, im.Season, im.Episode = e.SeriesID, e.Episode.SeasonNumber, e.Episode.EpisodeNumber
		}
		out = append(out, im)
	}
	return out
}

// --- Seerr ---

type Request struct {
	ID        int       `json:"id"`
	Status    int       `json:"status"` // 1 à valider, 2 approuvée, 3 refusée, 4 échec, 5 terminée
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Type      string    `json:"type"` // movie | tv
	Media     struct {
		TmdbID int `json:"tmdbId"`
		TvdbID int `json:"tvdbId"`
		Status int `json:"status"` // 5 disponible, 6 bloqué, 7 supprimé
	} `json:"media"`
	RequestedBy struct {
		DisplayName string `json:"displayName"`
	} `json:"requestedBy"`
	Seasons []struct {
		SeasonNumber int `json:"seasonNumber"`
	} `json:"seasons"`

	Info seerrTitle `json:"-"`
}

type seerrTitle struct {
	Title        string `json:"title"`
	Name         string `json:"name"`
	ReleaseDate  string `json:"releaseDate"`
	FirstAirDate string `json:"firstAirDate"`
	PosterPath   string `json:"posterPath"`
}

func (c *Client) requests(ctx context.Context) ([]Request, error) {
	var all []Request
	for {
		var page struct {
			PageInfo struct {
				Results int `json:"results"`
			} `json:"pageInfo"`
			Results []Request `json:"results"`
		}
		q := url.Values{"take": {"100"}, "skip": {strconv.Itoa(len(all))}, "sort": {"added"}, "filter": {"all"}}
		if err := c.get(ctx, c.cfg.Seerr, "/api/v1/request", q, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Results...)
		if len(page.Results) == 0 || len(all) >= page.PageInfo.Results {
			break
		}
	}
	for i := range all {
		r := &all[i]
		open := r.Status != 3 && r.Status != 5 && r.Media.Status < 5
		if !open && time.Since(r.CreatedAt) > historyWindow {
			continue
		}
		info, err := c.title(ctx, r.Type, r.Media.TmdbID)
		if err != nil {
			return nil, err
		}
		r.Info = info
	}
	return all, nil
}

func (c *Client) title(ctx context.Context, kind string, tmdb int) (seerrTitle, error) {
	key := fmt.Sprintf("/api/v1/%s/%d", kind, tmdb)
	c.mu.Lock()
	t, ok := c.titles[key]
	c.mu.Unlock()
	if ok {
		return t, nil
	}
	if err := c.get(ctx, c.cfg.Seerr, key, nil, &t); err != nil {
		if ctx.Err() != nil {
			return t, err
		}
		// Une fiche introuvable ne doit pas masquer toutes les autres demandes.
		return seerrTitle{Title: fmt.Sprintf("Média TMDB %d", tmdb)}, nil
	}
	if t.Title == "" {
		t.Title = t.Name
	}
	if t.ReleaseDate == "" {
		t.ReleaseDate = t.FirstAirDate
	}
	// shortcut: gardée jusqu'au redémarrage ; ajouter une expiration si des dates de sortie changent souvent.
	c.mu.Lock()
	c.titles[key] = t
	c.mu.Unlock()
	return t, nil
}

// --- Tautulli ---

// flex accepte les nombres que Tautulli renvoie tantôt bruts, tantôt entre guillemets.
type flex string

func (f *flex) UnmarshalJSON(b []byte) error {
	if s := strings.Trim(string(b), `"`); s != "null" {
		*f = flex(s)
	}
	return nil
}

func (f flex) int() int64 { n, _ := strconv.ParseInt(string(f), 10, 64); return n }

type Play struct {
	Kind      string
	RatingKey string
	Title     string
	Year      int
	AddedAt   time.Time
	Plays     int64
}

func (c *Client) tautulli(ctx context.Context, cmd string, q url.Values, out any) error {
	q.Set("cmd", cmd)
	var env struct {
		Response struct {
			Result string          `json:"result"`
			Data   json.RawMessage `json:"data"`
		} `json:"response"`
	}
	if err := c.get(ctx, c.cfg.Tautulli, "/api/v2", q, &env); err != nil {
		return err
	}
	if env.Response.Result != "success" {
		return errors.New("requête refusée")
	}
	if json.Unmarshal(env.Response.Data, out) != nil {
		return errors.New("réponse illisible")
	}
	return nil
}

func (c *Client) plays(ctx context.Context) ([]Play, error) {
	var libs []struct {
		ID   flex   `json:"section_id"`
		Type string `json:"section_type"`
	}
	if err := c.tautulli(ctx, "get_libraries", url.Values{}, &libs); err != nil {
		return nil, err
	}
	// Tautulli ne met pas seul son inventaire à jour : on lui demande de relire Plex une fois par jour.
	// Cela ne modifie que son propre cache.
	reread := time.Since(c.plexAt) > 24*time.Hour
	var out []Play
	for _, l := range libs {
		kind := map[string]string{"movie": "movie", "show": "series"}[l.Type]
		if kind == "" {
			continue
		}
		var table struct {
			Data []struct {
				RatingKey flex   `json:"rating_key"`
				Title     string `json:"title"`
				Year      flex   `json:"year"`
				AddedAt   flex   `json:"added_at"`
				PlayCount flex   `json:"play_count"`
			} `json:"data"`
		}
		q := url.Values{"section_id": {string(l.ID)}, "length": {"50000"}}
		if reread {
			q.Set("refresh", "true")
		}
		if err := c.tautulli(ctx, "get_library_media_info", q, &table); err != nil {
			return nil, err
		}
		for _, r := range table.Data {
			out = append(out, Play{Kind: kind, RatingKey: string(r.RatingKey), Title: r.Title, Year: int(r.Year.int()),
				AddedAt: time.Unix(r.AddedAt.int(), 0), Plays: r.PlayCount.int()})
		}
	}
	if reread {
		c.plexAt = time.Now()
	}
	return out, nil
}
