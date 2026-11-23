package organizer

import "testing"

func numberedFile(path string) File { return File{Path: path} }

func TestAssignEpisodes(t *testing.T) {
	eps := []tvEpisode{
		{1, 1, []string{"Die kleine Sara"}}, {1, 2, []string{"Der Abschied"}}, {1, 3, []string{"Folge 3"}},
		{2, 1, []string{"Neue Wege"}}, {2, 2, []string{"Der Abschied"}},
	}
	none := func(string) bool { return false }
	cases := []struct {
		name, path string
		season, ep int
		how        string
	}{
		{"title and number", "/d/01 Die kleine Sara.avi", 1, 1, autoByTitle},
		{"title beats a wrong number", "/d/05 Neue Wege.avi", 2, 1, autoByTitle},
		{"number settles a repeated title", "/d/05 Der Abschied.avi", 2, 2, autoByTitle},
		{"number when the title differs", "/d/03 Anders benannt.avi", 1, 3, autoByNumber},
		{"season folder", "/d/Staffel 2/02 Irgendwas.avi", 2, 2, autoByNumber},
	}
	for _, c := range cases {
		got, ok := assignEpisodes([]File{numberedFile(c.path)}, eps, none)[c.path]
		if !ok || *got.Season != c.season || *got.Episode != c.ep || got.Auto != c.how {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
	if got := assignEpisodes([]File{numberedFile("/d/99 Unbekannt.avi"), numberedFile("/d/Bonus.avi")}, eps, none); len(got) != 0 {
		t.Errorf("guessed: %v", got)
	}
	clash := []File{numberedFile("/d/a/01 X.avi"), numberedFile("/d/b/01 Y.avi")}
	if got := assignEpisodes(clash, eps, none); len(got) != 0 {
		t.Errorf("two files for one episode must stay open: %v", got)
	}
	used := []File{{Path: "/d/S01E01.avi", Season: 1, Episode: 1, Numbered: true}, numberedFile("/d/01 Y.avi")}
	if got := assignEpisodes(used, eps, none); len(got) != 0 {
		t.Errorf("episode already taken: %v", got)
	}
	skip := func(p string) bool { return p == "/d/01 Die kleine Sara.avi" }
	if got := assignEpisodes([]File{numberedFile("/d/01 Die kleine Sara.avi")}, eps, skip); len(got) != 0 {
		t.Errorf("left-out file numbered: %v", got)
	}
}

func TestStripAutoNumbersKeepsTypedOnes(t *testing.T) {
	n := 4
	c := &Choice{Files: map[string]FileChoice{
		"auto": {Season: &n, Episode: &n, Auto: autoByNumber},
		"out":  {Season: &n, Episode: &n, Auto: autoByTitle, Excluded: true},
		"mine": {Season: &n, Episode: &n},
	}}
	stripAutoNumbers(c)
	if _, ok := c.Files["auto"]; ok {
		t.Error("auto number kept")
	}
	if f := c.Files["out"]; !f.Excluded || f.Episode != nil {
		t.Errorf("excluded file: %+v", f)
	}
	if c.Files["mine"].Episode == nil {
		t.Error("typed number lost")
	}
}
