// Package fake simule Radarr, Sonarr, Seerr et Tautulli avec des données fictives.
package fake

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Key = "cle-de-test"

type obj = map[string]any
type list = []any

type Server struct {
	mu     sync.Mutex
	Writes []string // toute requête autre que GET
	Down   map[string]bool
	reread map[string]bool
	now    time.Time
}

func New(now time.Time) *Server {
	return &Server{now: now, Down: map[string]bool{}, reread: map[string]bool{}}
}

func (s *Server) SetDown(app string, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Down[app] = down
}

func (s *Server) Written() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.Writes...)
}

func (s *Server) ago(hours float64) string {
	return s.now.Add(-time.Duration(hours * float64(time.Hour))).UTC().Format(time.RFC3339)
}

// ServeHTTP répond sous /radarr, /sonarr, /seerr et /tautulli.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	app, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	s.mu.Lock()
	down := s.Down[app]
	if r.Method != http.MethodGet {
		s.Writes = append(s.Writes, r.Method+" "+r.URL.Path)
	}
	s.mu.Unlock()
	if down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	if r.Header.Get("X-Api-Key") != Key && r.URL.Query().Get("apikey") != Key {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var out any
	switch app {
	case "radarr":
		out = s.radarr(path)
	case "sonarr":
		out = s.sonarr(path)
	case "seerr":
		out = s.seerr(path)
	case "tautulli":
		switch r.URL.Query().Get("cmd") {
		case "pms_image_proxy":
			id, _ := strconv.Atoi(r.URL.Query().Get("rating_key"))
			drawPoster(w, id)
			return
		case "get_libraries":
			out = tautulli(list{obj{"section_id": "1", "section_type": "movie"}, obj{"section_id": 2, "section_type": "show"}, obj{"section_id": 3, "section_type": "artist"}})
		case "get_library_media_info":
			// Comme le vrai Tautulli, l'inventaire reste vide tant qu'on ne demande pas de relire Plex.
			id := r.URL.Query().Get("section_id")
			s.mu.Lock()
			s.reread[id] = s.reread[id] || r.URL.Query().Get("refresh") == "true"
			known := s.reread[id]
			s.mu.Unlock()
			rows := list{}
			if known {
				rows = s.plays(id)
			}
			out = tautulli(obj{"data": rows})
		}
	}
	if strings.Contains(path, "mediacover/") {
		id, _ := strconv.Atoi(strings.Split(path, "/")[3])
		drawPoster(w, id+map[string]int{"sonarr": 40}[app])
		return
	}
	if r.Method != http.MethodGet {
		out = obj{}
	}
	if out == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

func tautulli(data any) obj { return obj{"response": obj{"result": "success", "data": data}} }

func movie(id int, title string, year int, gb float64, file, available bool) obj {
	return obj{"id": id, "title": title, "originalTitle": title, "year": year, "tmdbId": 1000 + id, "status": map[bool]string{true: "released", false: "announced"}[available], "titleSlug": strconv.Itoa(1000 + id),
		"monitored": true, "hasFile": file, "isAvailable": available, "sizeOnDisk": int64(gb * 1e9), "alternateTitles": list{}}
}

func (s *Server) radarr(path string) any {
	switch path {
	case "api/v3/movie":
		ghost := movie(12, "Megalopolis", 2024, 0, false, true)
		ghost["monitored"] = false
		// Radarr peut juger disponible un film seulement annoncé.
		announced := movie(13, "The Odyssey", 2027, 0, false, true)
		announced["status"] = "announced"
		french := movie(2, "Spirited Away", 2001, 11.2, true, true)
		french["alternateTitles"] = list{obj{"title": "Le Voyage de Chihiro"}}
		return list{
			movie(1, "Barry Lyndon", 1975, 38.4, true, true), french,
			movie(3, "Stalker", 1979, 27.9, true, true), movie(4, "Paris, Texas", 1984, 22.1, true, true),
			movie(5, "Playtime", 1967, 31.6, true, true), movie(6, "Le Samouraï", 1967, 14.8, true, true),
			movie(7, "In the Mood for Love", 2000, 18.3, true, true), movie(8, "Mulholland Drive", 2001, 24.5, true, true),
			movie(9, "Le Cercle rouge", 1970, 0, false, true), movie(10, "Dune: Part Three", 2026, 0, false, false),
			movie(11, "Perfect Days", 2023, 9.7, true, true), ghost, announced,
		}
	case "api/v3/history/since":
		return list{
			obj{"movieId": 11, "eventType": "downloadFolderImported", "date": s.ago(3)},
			obj{"movieId": 7, "eventType": "downloadFolderImported", "date": s.ago(52)},
			obj{"movieId": 1, "eventType": "movieFileDeleted", "date": s.ago(5), "data": obj{"reason": "Upgrade"}},
			obj{"movieId": 1, "eventType": "downloadFolderImported", "date": s.ago(5)},
			obj{"movieId": 9, "eventType": "grabbed", "date": s.ago(4)},
		}
	case "api/v3/rootfolder":
		return list{obj{"path": "/movies", "unmappedFolders": list{obj{"name": "@eaDir"}, obj{"name": "Vieux rips 2014"}, obj{"name": "Sans titre (1998)"}}}}
	case "api/v3/diskspace":
		return list{obj{"path": "/", "freeSpace": 139e9, "totalSpace": 250e9}, obj{"path": "/movies", "freeSpace": 1.9e12, "totalSpace": 7.9e12}}
	}
	return nil
}

func series(id int, title string, year int, gb float64, seasons ...obj) obj {
	files := 0
	for _, se := range seasons {
		files += se["statistics"].(obj)["episodeFileCount"].(int)
	}
	return obj{"id": id, "title": title, "year": year, "tvdbId": 2000 + id, "titleSlug": strings.ToLower(strings.ReplaceAll(title, " ", "-")),
		"monitored": true, "statistics": obj{"sizeOnDisk": int64(gb * 1e9), "episodeFileCount": files}, "seasons": seasons}
}

func (s *Server) season(n, files, aired int, lastHours float64) obj {
	return obj{"seasonNumber": n, "monitored": true, "statistics": obj{"totalEpisodeCount": aired, "episodeFileCount": files, "episodeCount": aired, "previousAiring": s.ago(lastHours)}}
}

func (s *Server) sonarr(path string) any {
	switch path {
	case "api/v3/series":
		return list{
			series(1, "Severance", 2022, 96, s.season(1, 9, 9, 9999), s.season(2, 10, 10, 9999)),
			series(2, "The Leftovers", 2014, 141, s.season(1, 10, 10, 99999)),
			series(3, "Twin Peaks", 1990, 88, s.season(1, 5, 8, 99999)),
			series(5, "Bleach", 2004, 0, obj{"seasonNumber": 2, "monitored": false, "statistics": obj{"episodeFileCount": 0, "episodeCount": 0, "totalEpisodeCount": 21}}),
			series(4, "Slow Horses", 2022, 52, s.season(5, 5, 6, 6)),
		}
	case "api/v3/history/since":
		out := list{}
		for e := 1; e <= 6; e++ {
			out = append(out, obj{"seriesId": 1, "episodeId": e, "eventType": "downloadFolderImported", "date": s.ago(4 + float64(e)/60),
				"episode": obj{"seasonNumber": 2, "episodeNumber": e}})
		}
		return append(out, obj{"seriesId": 4, "episodeId": 50, "eventType": "downloadFolderImported", "date": s.ago(28), "episode": obj{"seasonNumber": 5, "episodeNumber": 5}})
	case "api/v3/rootfolder":
		return list{obj{"path": "/tv", "unmappedFolders": list{obj{"name": "Kaamelott backup"}}}}
	case "api/v3/diskspace":
		return list{obj{"path": "/tv", "freeSpace": 1.9e12, "totalSpace": 7.9e12}}
	}
	return nil
}

func (s *Server) request(id, status int, kind string, external, media int, by string, created, updated float64, seasons ...int) obj {
	se := list{}
	for _, n := range seasons {
		se = append(se, obj{"seasonNumber": n})
	}
	return obj{"id": id, "status": status, "type": kind, "createdAt": s.ago(created), "updatedAt": s.ago(updated),
		"media": obj{"tmdbId": external, "tvdbId": external, "status": media}, "requestedBy": obj{"displayName": by}, "seasons": se}
}

var titles = map[string]obj{
	"movie/1050": {"title": "La Chimera", "releaseDate": "2023-12-06"},
	"movie/1051": {"title": "Close-Up", "releaseDate": "1990-10-30"},
	"tv/2060":    {"name": "Scavengers Reign", "firstAirDate": "2023-10-19"},
	"movie/1009": {"title": "Le Cercle rouge", "releaseDate": "1970-10-20"},
	"movie/1010": {"title": "Dune: Part Three", "releaseDate": "2026-12-18"},
	"movie/1013": {"title": "The Odyssey", "releaseDate": "2027-07-17"},
	"tv/2005":    {"name": "Bleach", "firstAirDate": "2004-10-05"},
	"movie/1052": {"title": "Flow", "releaseDate": "2024-08-29"},
	"tv/2003":    {"name": "Twin Peaks", "firstAirDate": "1990-04-08"},
	"tv/2004":    {"name": "Slow Horses", "firstAirDate": "2022-04-01"},
	"tv/2001":    {"name": "Severance", "firstAirDate": "2022-02-18"},
}

func (s *Server) seerr(path string) any {
	if path == "api/v1/request" {
		all := list{
			s.request(1, 1, "movie", 1050, 2, "Camille", 5, 5), s.request(2, 1, "movie", 1051, 2, "Noé", 26, 26),
			s.request(3, 1, "tv", 2060, 2, "Camille", 9, 9, 1),
			s.request(4, 2, "movie", 1009, 3, "Inès", 24*12, 24*11), s.request(5, 2, "movie", 1052, 3, "Noé", 24*6, 24*5),
			s.request(6, 2, "tv", 2003, 4, "Inès", 24*20, 24*19, 1),
			s.request(7, 2, "movie", 1010, 3, "Camille", 24*40, 24*40), s.request(8, 2, "tv", 2004, 4, "Noé", 24*60, 24*60, 5),
			s.request(11, 2, "tv", 2005, 3, "Inès", 24*100, 24*100, 2), s.request(12, 2, "movie", 1013, 3, "Noé", 24*50, 24*50),
			s.request(9, 5, "tv", 2001, 5, "Inès", 24*9, 24*8, 2), s.request(10, 3, "movie", 1053, 1, "Noé", 24*30, 24*30),
		}
		return obj{"pageInfo": obj{"results": len(all)}, "results": all}
	}
	if t, ok := titles[strings.TrimPrefix(path, "api/v1/")]; ok {
		return t
	}
	if strings.HasSuffix(path, "/approve") || strings.HasSuffix(path, "/decline") {
		return obj{}
	}
	return nil
}

func (s *Server) plays(section string) list {
	row := func(key int, title string, year int, days float64, plays any) obj {
		at, _ := time.Parse(time.RFC3339, s.ago(days*24))
		return obj{"rating_key": strconv.Itoa(key), "title": title, "year": strconv.Itoa(year), "added_at": strconv.FormatInt(at.Unix(), 10), "play_count": plays}
	}
	if section == "2" {
		return list{row(21, "Severance", 2022, 300, 14), row(22, "The Leftovers", 2014, 210, nil)}
	}
	return list{
		row(1, "Barry Lyndon", 1975, 412, nil), row(2, "Le Voyage de Chihiro", 2001, 95, 0), row(3, "Stalker", 1979, 240, nil),
		row(4, "Paris, Texas", 1984, 61, nil), row(5, "Playtime", 1967, 330, nil), row(6, "Le Samouraï", 1967, 48, nil),
		row(7, "In the Mood for Love", 2000, 2, nil), row(8, "Mulholland Drive", 2001, 500, 3), row(9, "Vacances 2019", 2019, 150, nil),
	}
}

// drawPoster dessine une affiche abstraite, propre à chaque identifiant.
func drawPoster(w http.ResponseWriter, id int) {
	inks := []color.RGBA{{0xD9, 0x4F, 0x30, 255}, {0x1F, 0x3A, 0x5F, 255}, {0xE8, 0xB0, 0x4A, 255}, {0x2F, 0x6B, 0x5E, 255}, {0xEF, 0xE3, 0xCF, 255}, {0x7A, 0x2E, 0x4D, 255}, {0x12, 0x18, 0x20, 255}}
	bg, a, b := inks[id%7], inks[(id*3+2)%7], inks[(id*5+4)%7]
	const wd, ht = 300, 450
	img := image.NewRGBA(image.Rect(0, 0, wd, ht))
	cx, cy, rad := 80+float64(id*53%140), 120+float64(id*71%180), 60+float64(id*37%70)
	for y := range ht {
		for x := range wd {
			c := bg
			if math.Sin(float64(x)/(18+float64(id%5)*9)+float64(y)/40*float64(id%3))+float64(y)/float64(ht)*1.6 > 1.5 {
				c = a
			}
			if math.Hypot(float64(x)-cx, float64(y)-cy) < rad {
				c = b
			}
			img.SetRGBA(x, y, c)
		}
	}
	w.Header().Set("Content-Type", "image/png")
	png.Encode(w, img)
}
