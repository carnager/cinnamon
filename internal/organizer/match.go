package organizer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// TMDb performs one GET against the TMDb API.
type TMDb interface {
	Get(ctx context.Context, path string, values url.Values, dest any) error
}

// Candidate is one possible identity for a release.
type Candidate struct {
	Kind          string  `json:"kind"` // "movie" or "tv"
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"originalTitle,omitempty"`
	Year          int     `json:"year,omitempty"`
	Poster        string  `json:"poster,omitempty"`
	Overview      string  `json:"overview,omitempty"`
	Score         float64 `json:"score"`
}

const (
	confidentScore = 0.82
	clearMargin    = 0.04
)

var reUmlautSpelling = strings.NewReplacer("ae", "ä", "oe", "ö", "ue", "ü", "Ae", "Ä", "Oe", "Ö", "Ue", "Ü")

func tokens(s string) []string {
	s = strings.ToLower(normMap.Replace(strings.ToLower(ASCIIName(s))))
	return regexp.MustCompile(`[^\pL\pN]+`).Split(strings.Trim(s, " "), -1)
}

// significant drops the joining words that differ between languages and
// spellings: "Wallace und Gromit" is "Wallace & Gromit".
func significant(s string) []string {
	var out []string
	for _, t := range tokens(strings.ReplaceAll(s, "&", " ")) {
		if t != "" && t != "und" && t != "and" {
			out = append(out, t)
		}
	}
	return out
}

// firstSegment is the part before a subtitle: "Exit - Der Film" -> "Exit".
func firstSegment(s string) string {
	if i := regexp.MustCompile(`\s[-–—]\s|:\s`).FindStringIndex(s); i != nil {
		return s[:i[0]]
	}
	return s
}

func nameSimilarity(a, b string) float64 {
	na, nb := normTitle(a), normTitle(b)
	if na == "" || nb == "" {
		return 0
	}
	if na == nb {
		return 1
	}
	ta, tb := significant(a), significant(b)
	if strings.Join(ta, " ") == strings.Join(tb, " ") && len(ta) > 0 {
		return 0.98
	}
	// German titles add a subtitle: one name is the other's main title.
	if sa, sb := normTitle(firstSegment(a)), normTitle(firstSegment(b)); (sa == nb && sa != na) || (sb == na && sb != nb) {
		return 0.92
	}
	// One name starts with the whole of the other ("Exit Ein Near Future
	// Thriller" for "Exit"): worth suggesting, never enough to decide alone.
	if len(ta) > 0 && len(tb) > 0 {
		short, long := ta, tb
		if len(short) > len(long) {
			short, long = long, short
		}
		if strings.Join(long[:len(short)], " ") == strings.Join(short, " ") {
			return 0.75
		}
	}
	setA, setB := map[string]bool{}, map[string]bool{}
	for _, t := range ta {
		setA[t] = true
	}
	for _, t := range tb {
		setB[t] = true
	}
	common := 0
	for t := range setA {
		if setB[t] {
			common++
		}
	}
	if len(setA)+len(setB) == 0 {
		return 0
	}
	// The same words in another order are a different title: "Girl Lost" is
	// not "Lost Girl".
	if common == len(setA) && common == len(setB) {
		return 0.6
	}
	return 0.8 * 2 * float64(common) / float64(len(setA)+len(setB))
}

// scoreCandidate compares a release's title and year with a candidate. German
// releases often carry both names ("La Isla Minima Moerderland").
func scoreCandidate(title string, year int, c Candidate) float64 {
	best := max(nameSimilarity(title, c.Title), nameSimilarity(title, c.OriginalTitle), nameSimilarity(title, c.OriginalTitle+" "+c.Title))
	bonus := 0.1 // no year to compare
	if year > 0 && c.Year > 0 {
		switch d := abs(year - c.Year); {
		case d == 0:
			bonus = 0.2
		case d == 1:
			bonus = 0.14
		default:
			bonus = -0.1
		}
	}
	return best*0.8 + bonus
}

type tmdbResult struct {
	ID            int     `json:"id"`
	Title         string  `json:"title"`
	Name          string  `json:"name"`
	OriginalTitle string  `json:"original_title"`
	OriginalName  string  `json:"original_name"`
	ReleaseDate   string  `json:"release_date"`
	FirstAirDate  string  `json:"first_air_date"`
	PosterPath    string  `json:"poster_path"`
	Overview      string  `json:"overview"`
	Popularity    float64 `json:"popularity"`
}

func (r tmdbResult) candidate(kind string) Candidate {
	c := Candidate{Kind: kind, ID: r.ID, Title: r.Title, OriginalTitle: r.OriginalTitle, Poster: r.PosterPath, Overview: r.Overview}
	date := r.ReleaseDate
	if kind == "tv" {
		c.Title, c.OriginalTitle, date = r.Name, r.OriginalName, r.FirstAirDate
	}
	if len(date) >= 4 {
		c.Year, _ = strconv.Atoi(date[:4])
	}
	return c
}

// cached runs fetch once per key; results persist across restarts.
func (s *Service) cached(ctx context.Context, key string, dest any, fetch func() (any, error)) error {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT payload FROM organizer_cache WHERE key = ? AND fetched_at > datetime('now', '-30 days')`, key).Scan(&raw)
	if err == nil {
		return json.Unmarshal([]byte(raw), dest)
	}
	value, err := fetch()
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `INSERT INTO organizer_cache(key, payload, fetched_at) VALUES (?, ?, CURRENT_TIMESTAMP)
ON CONFLICT(key) DO UPDATE SET payload = excluded.payload, fetched_at = CURRENT_TIMESTAMP`, key, string(data))
	return json.Unmarshal(data, dest)
}

func (s *Service) searchOnce(ctx context.Context, kind, query string, year int) ([]Candidate, error) {
	key := fmt.Sprintf("search:%s:%d:%s", kind, year, strings.ToLower(query))
	var out []Candidate
	err := s.cached(ctx, key, &out, func() (any, error) {
		values := url.Values{"query": {query}, "language": {"de-DE"}, "include_adult": {"false"}}
		if year > 0 {
			if kind == "movie" {
				values.Set("primary_release_year", strconv.Itoa(year))
			} else {
				values.Set("first_air_date_year", strconv.Itoa(year))
			}
		}
		var res struct {
			Results []tmdbResult `json:"results"`
		}
		if err := s.tmdb.Get(ctx, "/3/search/"+kind, values, &res); err != nil {
			return nil, err
		}
		list := make([]Candidate, 0, min(len(res.Results), 10))
		for _, r := range res.Results[:min(len(res.Results), 10)] {
			list = append(list, r.candidate(kind))
		}
		return list, nil
	})
	return out, err
}

// Search finds candidates for a title, relaxing the query until something
// turns up: without the year, with umlauts restored ("Laemmer" -> "Lämmer"),
// then with only the first words, since release names often append a German
// subtitle TMDb does not have.
func (s *Service) Search(ctx context.Context, kind, title string, year int) ([]Candidate, error) {
	if s.tmdb == nil {
		return nil, fmt.Errorf("TMDb is not configured")
	}
	type attempt struct {
		q string
		y int
	}
	attempts := []attempt{{title, year}}
	if year > 0 {
		attempts = append(attempts, attempt{title, 0})
	}
	if restored := reUmlautSpelling.Replace(title); restored != title {
		attempts = append(attempts, attempt{restored, year})
	}
	if words := strings.Fields(title); len(words) >= 4 {
		short := strings.Join(words[:(len(words)+1)/2], " ")
		attempts = append(attempts, attempt{short, year})
		if restored := reUmlautSpelling.Replace(short); restored != short {
			attempts = append(attempts, attempt{restored, year})
		}
	}
	var list []Candidate
	for _, a := range attempts {
		found, err := s.searchOnce(ctx, kind, a.q, a.y)
		if err != nil {
			return nil, err
		}
		if len(found) > 0 {
			list = found
			break
		}
	}
	for i := range list {
		list[i].Score = scoreCandidate(title, year, list[i])
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Score > list[j].Score })
	return list, nil
}

// bestMatch searches the kinds a release could be and judges the result.
func (s *Service) bestMatch(ctx context.Context, r *Release) (best *Candidate, confident bool, err error) {
	var kinds []string
	switch r.Kind {
	case KindMovie:
		kinds = []string{"movie"}
	case KindEpisode, KindSeason, KindSeries:
		kinds = []string{"tv"}
	default:
		kinds = []string{"movie", "tv"}
	}
	var all []Candidate
	for _, k := range kinds {
		list, err := s.Search(ctx, k, r.Title, r.Year)
		if err != nil {
			return nil, false, err
		}
		all = append(all, list...)
	}
	if len(all) == 0 {
		return nil, false, nil
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Score > all[j].Score })
	top := all[0]
	clear := len(all) == 1 || top.Score-all[1].Score >= clearMargin
	// Two results with the same name need a year to tell them apart.
	if !clear && r.Year > 0 && top.Year == r.Year && all[1].Year != r.Year {
		clear = true
	}
	// An undetermined release stays for review even with a good guess.
	return &top, top.Score >= confidentScore && clear && r.Kind != KindUnknown, nil
}

// Details loads a chosen title by ID.
func (s *Service) Details(ctx context.Context, kind string, id int) (Candidate, error) {
	var out Candidate
	if s.tmdb == nil {
		return out, fmt.Errorf("TMDb is not configured")
	}
	err := s.cached(ctx, fmt.Sprintf("details:%s:%d", kind, id), &out, func() (any, error) {
		var r tmdbResult
		if err := s.tmdb.Get(ctx, fmt.Sprintf("/3/%s/%d", kind, id), url.Values{"language": {"de-DE"}}, &r); err != nil {
			return nil, err
		}
		return r.candidate(kind), nil
	})
	return out, err
}

// SeasonTitles returns episode number -> title for one season.
func (s *Service) SeasonTitles(ctx context.Context, showID, season int) (map[int]string, error) {
	if s.tmdb == nil {
		return nil, fmt.Errorf("TMDb is not configured")
	}
	out := map[int]string{}
	err := s.cached(ctx, fmt.Sprintf("season:%d:%d", showID, season), &out, func() (any, error) {
		var res struct {
			Episodes []struct {
				Number int    `json:"episode_number"`
				Name   string `json:"name"`
			} `json:"episodes"`
		}
		if err := s.tmdb.Get(ctx, fmt.Sprintf("/3/tv/%d/season/%d", showID, season), url.Values{"language": {"de-DE"}}, &res); err != nil {
			return nil, err
		}
		titles := make(map[int]string, len(res.Episodes))
		for _, e := range res.Episodes {
			titles[e.Number] = e.Name
		}
		return titles, nil
	})
	return out, err
}
