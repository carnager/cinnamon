package organizer

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeLister map[string][]string

func (f fakeLister) List(_ context.Context, path string) ([]string, error) {
	names, ok := f[filepath.Base(path)]
	if !ok {
		return nil, errors.New("locked")
	}
	return names, nil
}

func touch(t *testing.T, root, rel string, size int64) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil { // sparse
		t.Fatal(err)
	}
}

func TestDetectShapes(t *testing.T) {
	root := t.TempDir()
	const big = 700 << 20
	touch(t, root, "Some.Film.2019.German.1080p.WEB.x264-X/some-film.mkv", big)
	touch(t, root, "Some.Film.2019.German.1080p.WEB.x264-X/sample/some-film-sample.mkv", 30<<20)
	touch(t, root, "Loose.Show.S02E05.German.720p.WEB.x264-X.mkv", big)
	for _, e := range []string{"01", "02", "03"} {
		touch(t, root, "Pack.Show.S01.German.720p.WEB.x264-X/Pack.Show.S01E"+e+".German.720p.WEB.x264-X/pack-e"+e+".mkv", big)
	}
	touch(t, root, "Two.Seasons.S01-S02.German.WEB/S01/Two.Seasons.S01E01.mkv", big)
	touch(t, root, "Two.Seasons.S01-S02.German.WEB/S02/Two.Seasons.S02E01.mkv", big)
	touch(t, root, "Packed.Film.2012.German.1080p.BluRay.x264-X/packed.rar", big)
	touch(t, root, "Packed.Film.2012.German.1080p.BluRay.x264-X/packed.r00", big)
	touch(t, root, "Packed.Film.2012.German.1080p.BluRay.x264-X/packed.r01", big)
	touch(t, root, "Broken.Film.2013.German.1080p.BluRay.x264-X/broken.rar", big)
	touch(t, root, "Broken.Film.2013.German.1080p.BluRay.x264-X/broken.r00", big)
	touch(t, root, "Broken.Film.2013.German.1080p.BluRay.x264-X/broken.r02", big)
	touch(t, root, "Locked.Film.2014.German.1080p.BluRay.x264-X/locked.rar", big)
	touch(t, root, "Some_Band-Album-2024-FLAC/01.flac", 40<<20)
	touch(t, root, "No.Markers.German.1080p.BluRay.x264-X/film.mkv", big)
	lister := fakeLister{"packed.rar": {"packed.mkv"}, "broken.rar": {"broken.mkv"}}
	got, err := Detect(context.Background(), root, lister, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Release{}
	for _, r := range got {
		by[r.Entry] = r
	}
	want := map[string]string{
		"Some.Film.2019.German.1080p.WEB.x264-X":       KindMovie,
		"Loose.Show.S02E05.German.720p.WEB.x264-X.mkv": KindEpisode,
		"Pack.Show.S01.German.720p.WEB.x264-X":         KindSeason,
		"Two.Seasons.S01-S02.German.WEB":               KindSeries,
		"Packed.Film.2012.German.1080p.BluRay.x264-X":  KindMovie,
		"Broken.Film.2013.German.1080p.BluRay.x264-X":  KindMovie,
		"Locked.Film.2014.German.1080p.BluRay.x264-X":  KindIgnored,
		"Some_Band-Album-2024-FLAC":                    KindIgnored,
		"No.Markers.German.1080p.BluRay.x264-X":        KindUnknown,
	}
	for entry, kind := range want {
		if by[entry].Kind != kind {
			t.Errorf("%s: kind %q, want %q (%s)", entry, by[entry].Kind, kind, by[entry].Reason)
		}
	}
	if n := len(by["Some.Film.2019.German.1080p.WEB.x264-X"].Files); n != 1 {
		t.Errorf("sample counted: %d files", n)
	}
	pack := by["Pack.Show.S01.German.720p.WEB.x264-X"]
	if len(pack.Files) != 3 || pack.Files[2].Episode != 3 || pack.Files[2].Season != 1 {
		t.Errorf("episode folders not grouped: %+v", pack.Files)
	}
	if !by["Packed.Film.2012.German.1080p.BluRay.x264-X"].Archived {
		t.Error("archive not detected")
	}
	if len(by["Packed.Film.2012.German.1080p.BluRay.x264-X"].Problems) != 0 {
		t.Errorf("complete set flagged: %v", by["Packed.Film.2012.German.1080p.BluRay.x264-X"].Problems)
	}
	if len(by["Broken.Film.2013.German.1080p.BluRay.x264-X"].Problems) == 0 {
		t.Error("missing volume not flagged")
	}
	if by["Locked.Film.2014.German.1080p.BluRay.x264-X"].Reason != "Archive is locked or unreadable" {
		t.Errorf("locked: %q", by["Locked.Film.2014.German.1080p.BluRay.x264-X"].Reason)
	}
	// A file still being written is not offered yet.
	fresh, _ := Detect(context.Background(), root, lister, time.Now())
	if len(fresh) == 0 || !fresh[0].Busy {
		t.Error("just-written files should count as busy")
	}
}

func TestScoreUsesBothNamesAndYear(t *testing.T) {
	right := Candidate{Title: "La isla mínima - Mörderland", OriginalTitle: "La isla mínima", Year: 2014}
	if got := scoreCandidate("Bastard", 2012, Candidate{Title: "Bastardi III", Year: 2012}); got >= confidentScore {
		t.Errorf("substring match is confident: %.2f", got)
	}
	wrong := Candidate{Title: "Mörderland", Year: 2001}
	if a, b := scoreCandidate("La Isla Minima Moerderland", 2014, right), scoreCandidate("La Isla Minima Moerderland", 2014, wrong); a < confidentScore || a <= b {
		t.Errorf("right=%.2f wrong=%.2f", a, b)
	}
}

func TestNameSimilarity(t *testing.T) {
	cases := []struct {
		a, b     string
		min, max float64
	}{
		{"Girl Lost", "Lost Girl", 0, 0.7},
		{"Wallace und Gromit Auf Leben und Brot", "Wallace & Gromit - Auf Leben und Brot", 0.95, 1},
		{"Das Vergessen", "Das Vergessen - Spurlos im Moor", 0.9, 1},
		{"The Quiet", "Die blaue Grenze", 0, 0.2},
		{"Bastard", "Bastardi III", 0, 0.5},
		{"Bastard", "Bastard Out of Carolina", 0, 0.76},
	}
	for _, c := range cases {
		if got := nameSimilarity(c.a, c.b); got < c.min || got > c.max {
			t.Errorf("%q vs %q = %.2f, want %.2f..%.2f", c.a, c.b, got, c.min, c.max)
		}
	}
}

// A weak guess must never claim ownership or pick a folder.
func TestWeakMatchDoesNotDecide(t *testing.T) {
	owned := &LibMovie{Title: "Die blaue Grenze", Year: 2005}
	show := &LibShow{Title: "The Office", HasID: true, Episodes: map[[2]int]bool{{1, 1}: true}}
	idx := &Index{
		moviesTMDB: map[int]*LibMovie{7: owned}, moviesIMDB: map[string]*LibMovie{}, moviesName: map[string][]*LibMovie{},
		showsTMDB: map[int]*LibShow{5: show}, showsName: map[string]*LibShow{normTitle("The Office"): show},
	}
	movie := &entry{Release: Release{Kind: KindMovie, Title: "The Quiet", Year: 2005}, Match: &Match{Candidate: Candidate{Kind: "movie", ID: 7, Title: "Die blaue Grenze"}}}
	movie.judge(idx)
	if movie.Status != StatusReview {
		t.Errorf("weak movie guess: %s", movie.Status)
	}
	// Same name, different confirmed show: a new show, not this folder.
	other := &entry{
		Release: Release{Kind: KindEpisode, Title: "The Office", Files: []File{{Season: 1, Episode: 1, Numbered: true}}},
		Match:   &Match{Candidate: Candidate{Kind: "tv", ID: 99, Title: "The Office"}, Confident: true},
	}
	other.judge(idx)
	if other.Status != StatusNew || other.StatusText != "New show" {
		t.Errorf("same-name show: %s / %s", other.Status, other.StatusText)
	}
}
