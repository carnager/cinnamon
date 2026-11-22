package organizer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"popcorn/internal/media"
)

// Extras are nice to have: a missing logo is a warning, never a failed import.

const (
	actorImageSize = "h632"
	maxActorImages = 40
	themeBase      = "http://tvthemes.plexapp.com/"
)

// saveLogo stores the best PNG logo. TMDb also offers SVGs, which nothing here
// can display.
func (s *Service) saveLogo(ctx context.Context, dir string, logos []tmdbImage, original string, warnings *[]string) {
	var png []tmdbImage
	for _, l := range logos {
		if strings.EqualFold(filepath.Ext(l.Path), ".png") {
			png = append(png, l)
		}
	}
	if path := pickImage(png, "en", "de", "", original); path != "" {
		s.saveArtwork(ctx, dir, "clearlogo.png", path, warnings)
	}
}

// saveActors stores portraits in .actors, named the way the scanner looks them up.
func (s *Service) saveActors(ctx context.Context, dir string, c tmdbCredits, warnings *[]string) {
	type job struct{ name, profile string }
	var jobs []job
	seen := map[string]bool{}
	for _, a := range c.Cast {
		if len(jobs) >= maxActorImages {
			break
		}
		name := media.ActorImageFile(a.Name)
		if a.Profile == "" || name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		jobs = append(jobs, job{name, a.Profile})
	}
	if len(jobs) == 0 {
		return
	}
	actors := filepath.Join(dir, ".actors")
	if err := os.MkdirAll(actors, 0o755); err != nil {
		*warnings = append(*warnings, "Could not save actor images: "+err.Error())
		return
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	limit := make(chan struct{}, 4)
	for _, j := range jobs {
		wg.Add(1)
		limit <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-limit }()
			data, err := s.fetchImage(ctx, actorImageSize+j.profile)
			if err == nil {
				err = writeNew(filepath.Join(actors, j.name), data)
			}
			if err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if failed > 0 && ctx.Err() == nil {
		*warnings = append(*warnings, fmt.Sprintf("%d of %d actor images could not be saved", failed, len(jobs)))
	}
}

// downloadTheme returns a show's theme, or nil if the source has none, which
// is common and not a problem.
func downloadTheme(ctx context.Context, tvdb int) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%d.mp3", themeBase, tvdb), nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 30<<20))
}

func isMP3(b []byte) bool {
	return bytes.HasPrefix(b, []byte("ID3")) || (len(b) > 1 && b[0] == 0xFF && b[1]&0xE0 == 0xE0)
}

func (s *Service) saveTheme(ctx context.Context, dir string, tvdb int, warnings *[]string) {
	if tvdb <= 0 {
		return
	}
	data, err := s.fetchTheme(ctx, tvdb)
	if err == nil && data != nil && !isMP3(data) {
		err = fmt.Errorf("not an MP3")
	}
	if err == nil && data != nil {
		err = writeNew(filepath.Join(dir, "theme.mp3"), data)
	}
	if err != nil && ctx.Err() == nil {
		*warnings = append(*warnings, "Could not save theme music: "+err.Error())
	}
}

func (s *Service) seasonPoster(ctx context.Context, show, season int, original string) string {
	var out tmdbImages
	err := s.cached(ctx, fmt.Sprintf("images:season:%d:%d:%s", show, season, original), &out, func() (any, error) {
		var m tmdbImages
		err := s.tmdb.Get(ctx, fmt.Sprintf("/3/tv/%d/season/%d/images", show, season), url.Values{"include_image_language": {imageLanguages(original)}}, &m)
		return m, err
	})
	if err != nil {
		return ""
	}
	return pickImage(out.Posters, "en", "de", "", original)
}

func seasonPosterName(season int) string {
	if season == 0 {
		return "season-specials-poster.jpg"
	}
	return fmt.Sprintf("season%02d-poster.jpg", season)
}

// hasSeasonArt looks wherever the library keeps a season's poster.
func hasSeasonArt(showDir, seasonDir string, season int) bool {
	for _, p := range []string{
		filepath.Join(seasonDir, seasonPosterName(season)),
		filepath.Join(showDir, seasonPosterName(season)),
		filepath.Join(seasonDir, "poster.jpg"),
	} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// writeSeasonPosters adds posters for seasons that lack one. In an existing
// show they travel as sidecars of the season's first new episode.
func (s *Service) writeSeasonPosters(ctx context.Context, showID int, original string, done []stagedFile, staging string, plan *Plan, warnings *[]string) {
	handled := map[int]bool{}
	for i := range done {
		f := &done[i]
		season := f.plan.Season
		if handled[season] {
			continue
		}
		handled[season] = true
		rel := filepath.Dir(f.plan.Target)
		dir := filepath.Join(staging, rel)
		if season == 0 {
			// Specials keep their poster in the show folder, which an
			// existing show doesn't get new files in.
			if plan.ExistsAs != "" {
				continue
			}
			dir = filepath.Join(staging, plan.Folder)
		} else if plan.ExistsAs != "" && hasSeasonArt(filepath.Join(plan.Root, plan.Folder), filepath.Join(plan.Root, rel), season) {
			continue
		}
		path := s.seasonPoster(ctx, showID, season, original)
		if path == "" {
			continue
		}
		name := seasonPosterName(season)
		s.saveArtwork(ctx, dir, name, path, warnings)
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil && season != 0 {
			f.sidecars = append(f.sidecars, name)
		}
	}
}
