package organizer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFanartLogoChoice(t *testing.T) {
	a := fanartArt{
		HDMovieLogo: []fanartImage{
			{URL: "https://assets.fanart.tv/zh.png", Lang: "zh", Likes: "99"},
			{URL: "http://assets.fanart.tv/de.png", Lang: "de", Likes: "9"},
			{URL: "https://evil.example/en.png", Lang: "en", Likes: "99"},
		},
		MovieLogo: []fanartImage{{URL: "https://assets.fanart.tv/en-sd.png", Lang: "en", Likes: "1"}},
	}
	if got := fanartLogoURL(a, "fr"); got != "https://assets.fanart.tv/en-sd.png" {
		t.Errorf("language should win over HD: %q", got)
	}
	a.MovieLogo = nil
	if got := fanartLogoURL(a, "fr"); got != "https://assets.fanart.tv/de.png" {
		t.Errorf("got %q", got)
	}
	if got := fanartLogoURL(fanartArt{TVLogo: []fanartImage{{URL: "https://assets.fanart.tv/zh.png", Lang: "zh"}}}, "no"); got != "" {
		t.Errorf("unrelated language chosen: %q", got)
	}
}

func TestFanartClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v3/movies/10":
			_, _ = w.Write([]byte(`{"hdmovielogo":[{"url":"https://assets.fanart.tv/a.png","lang":"en","likes":"2"}]}`))
		case "/v3/tv/1":
			http.Error(w, "bad key", http.StatusUnauthorized)
		default:
			http.NotFound(w, r)
		}
	}))
	old := fanartBase
	fanartBase = srv.URL
	defer func() { fanartBase = old }()
	ctx := context.Background()
	if a, err := fetchFanart(ctx, "secret", "movies", 10); err != nil || len(a.HDMovieLogo) != 1 {
		t.Fatalf("%+v %v", a, err)
	}
	if a, err := fetchFanart(ctx, "secret", "movies", 11); err != nil || len(a.HDMovieLogo) != 0 {
		t.Fatalf("unknown title: %+v %v", a, err)
	}
	if _, err := fetchFanart(ctx, "secret", "tv", 1); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error: %v", err)
	}
	srv.Close()
	if _, err := fetchFanart(ctx, "secret", "movies", 10); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("network error leaks the key: %v", err)
	}
}

func TestFanartLogoFirstThenTMDb(t *testing.T) {
	h := newHarness(t)
	h.s.fetchFanart = func(context.Context, string, int) (fanartArt, error) {
		return fanartArt{HDMovieLogo: []fanartImage{{URL: "https://assets.fanart.tv/fan.png", Lang: "en"}}}, nil
	}
	dir := t.TempDir()
	var warnings []string
	if !h.s.saveFanartLogo(h.ctx, dir, "movies", 10, "en", &warnings) {
		t.Fatal("fanart logo not saved")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "clearlogo.png")); !strings.HasSuffix(string(b), "fan.png") {
		t.Errorf("logo %q", b)
	}
	h.s.fetchFanart = func(context.Context, string, int) (fanartArt, error) { return fanartArt{}, nil }
	if h.s.saveFanartLogo(h.ctx, t.TempDir(), "movies", 11, "en", &warnings) {
		t.Error("claimed a logo fanart.tv doesn't have")
	}
	if len(warnings) != 0 {
		t.Errorf("warnings: %v", warnings)
	}
}

// A whole import asks fanart.tv with the right kind and id.
func TestImportsAskFanartWithTheRightID(t *testing.T) {
	h := newHarness(t)
	var asked []string
	h.s.fetchFanart = func(_ context.Context, kind string, id int) (fanartArt, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		asked = append(asked, fmt.Sprintf("%s:%d", kind, id))
		return fanartArt{HDTVLogo: []fanartImage{{URL: "https://assets.fanart.tv/show.png", Lang: "en"}}}, nil
	}
	h.video("Still.Water.S01.German.720p.WEB.x264-X/a.s01e01.mkv")
	h.video("Still.Water.S01.German.720p.WEB.x264-X/a.s01e02.mkv")
	h.video("Ausloeschung.2018.German.DL.1080p.BluRay.x264-RH/rh-a.mkv")
	h.scan()
	for _, name := range []string{"Still.Water", "Ausloeschung"} {
		id, err := h.s.Import(h.ctx, h.release(name).ID)
		if err != nil {
			t.Fatal(err)
		}
		if j := h.job(id); j.Status != JobDone {
			t.Fatalf("job: %+v", j)
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if strings.Join(asked, " ") != "tv:777 movies:10" {
		t.Errorf("asked %v", asked)
	}
	logo, _ := os.ReadFile(filepath.Join(h.shows, "Stilles Wasser (2022)", "clearlogo.png"))
	if !strings.HasSuffix(string(logo), "show.png") {
		t.Errorf("show logo %q", logo)
	}
}
