package organizer

import "testing"

func TestParseName(t *testing.T) {
	cases := []struct {
		in   string
		want Parsed
	}{
		{"Der.Abgrund.2023.German.EAC3.NF.WEB.H264-WESPE", Parsed{Title: "Der Abgrund", Year: 2023}},
		{"Das.Schweigen.der.Laemmer.1991.German.AC3.BDRip.x264-DHARMA", Parsed{Title: "Das Schweigen der Laemmer", Year: 1991}},
		{"Blade.Runner.2049.2017.German.DL.1080p.BluRay.x264-X", Parsed{Title: "Blade Runner 2049", Year: 2017}},
		{"2012.2009.German.DL.1080p.BluRay.x264-X", Parsed{Title: "2012", Year: 2009}},
		{"Into.the.White.German.DL.1080p.BluRay.x264-EXQUiSiTE", Parsed{Title: "Into the White"}},
		{"Star.Trek.Lower.Decks.S02.GERMAN.DL.720p.BDRiP.x264-TSCC", Parsed{Title: "Star Trek Lower Decks", Season: 2, SeasonPack: true}},
		{"The.Last.of.Us.S02E05.German.DL.AC3D.1080p.DV.HDR.MAX.WEB.H265-ZeroTwo", Parsed{Title: "The Last of Us", HasEpisode: true, Season: 2, Episode: 5}},
		{"Show.Name.S01E01E02.German.720p.WEB.x264-X", Parsed{Title: "Show Name", HasEpisode: true, Season: 1, Episode: 1, EpisodeEnd: 2}},
		{"Doctor.Who.2005.S03E04.German.720p.x264-X", Parsed{Title: "Doctor Who", Year: 2005, HasEpisode: true, Season: 3, Episode: 4}},
		{"Yes Minister 1980 Complete Seasons 1 to 3 TVRip x264 [i_c]", Parsed{Title: "Yes Minister", Year: 1980, SeasonPack: true, Season: 1, SeasonEnd: 3}},
		{"Fussball.1.Bundesliga.2022-2023.14.Spieltag.German.720p.x264-X", Parsed{Title: "Fussball 1 Bundesliga 2022-2023 14 Spieltag"}},
		{"Some.Film.2019.German.DD5.1x264-X", Parsed{Title: "Some Film", Year: 2019}},
		{"Der Kirschblütenfall", Parsed{Title: "Der Kirschblütenfall"}},
	}
	for _, c := range cases {
		if got := ParseName(c.in); got != c.want {
			t.Errorf("%s\n got %+v\nwant %+v", c.in, got, c.want)
		}
	}
}

func TestNaming(t *testing.T) {
	if got := MovieBase("Bridge of Spies - Der Unterhändler", 2015); got != "Bridge of Spies - Der Unterhaendler (2015)" {
		t.Error(got)
	}
	if got := EpisodeBase("Die Brücke: Transit in den Tod", 2, 1, 2, []string{"Teil 1", "Teil 2"}); got != "Die Bruecke Transit in den Tod - S02E01 S02E02 - Teil 1 - Teil 2" {
		t.Error(got)
	}
	if got := SeasonFolder(0); got != "Specials" {
		t.Error(got)
	}
}

func TestRestoreUmlauts(t *testing.T) {
	for in, want := range map[string]string{
		"Toedliche Verfuehrung":                "Tödliche Verführung",
		"toedliche verfuehrung":                "tödliche verführung",
		"Under the Skin Toedliche Verfuehrung": "Under the Skin Tödliche Verführung",
		"Ueber die Raeuber und Maedchen":       "Über die Räuber und Mädchen",
		"Fuer den Koenig":                      "Für den König",
		"Der Baer":                             "Der Bär",
		"Ausloeschung":                         "Auslöschung",
		"Die neuen Abenteuer der Frauen":       "Die neuen Abenteuer der Frauen",
		"Blue True Rescue Queen":               "Blue True Rescue Queen",
		"Joe Chloe Poe Phoenix":                "Joe Chloe Poe Phoenix",
		"Michael Israel Samuel Duell":          "Michael Israel Samuel Duell",
		"Neue Grauen Mauern Sauerkraut":        "Neue Grauen Mauern Sauerkraut",
		"Das Abenteuer der Maedchen":           "Das Abenteuer der Mädchen",
	} {
		if got := restoreUmlauts(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestLaterSearchesDoNotOutvoteTheFirst(t *testing.T) {
	const title = "The Boy and the Heron"
	right := Candidate{Kind: "movie", ID: 1, Title: "Der Junge und der Reiher", OriginalTitle: "Kimitachi", Year: 2023}
	loose := Candidate{Kind: "movie", ID: 2, Title: "The Boy and the Crow", Year: 2015}
	same := Candidate{Kind: "movie", ID: 3, Title: "The Boy and the Heron", Year: 2023}
	oldNamesake := Candidate{Kind: "movie", ID: 4, Title: "The Boy and the Heron", Year: 1970}
	for _, c := range []*Candidate{&right, &loose, &same, &oldNamesake} {
		c.Score = scoreCandidate(title, 2023, *c)
	}
	list := []Candidate{right, loose, oldNamesake}
	rankLaterHits(list, map[string]bool{candidateKey(right): true}, title, 2023)
	for _, c := range list[1:] {
		if c.Score >= list[0].Score {
			t.Errorf("%s (%d) outranks the first search's result", c.Title, c.Year)
		}
	}
	list = []Candidate{right, same}
	rankLaterHits(list, map[string]bool{candidateKey(right): true}, title, 2023)
	if list[1].Score <= list[0].Score {
		t.Error("an exact name and year should lead")
	}
}

func TestKnownFilmBeatsObscureNamesake(t *testing.T) {
	const title = "Presence"
	short := Candidate{Kind: "movie", ID: 1, Title: "Presence", Year: 2024, Votes: 2}
	film := Candidate{Kind: "movie", ID: 2, Title: "Presence", Year: 2025, Votes: 900}
	old := Candidate{Kind: "movie", ID: 3, Title: "Presence", Year: 1999, Votes: 5000}
	for _, c := range []*Candidate{&short, &film, &old} {
		c.Score = scoreCandidate(title, 2024, *c)
	}
	list := []Candidate{short, film, old}
	preferKnownNamesake(list, title, 2024)
	if list[1].Score-list[0].Score < clearMargin {
		t.Errorf("the known film should clearly lead: %v vs %v", list[1].Score, list[0].Score)
	}
	if list[2].Score >= list[1].Score {
		t.Error("a film from another decade must not win on votes")
	}
	a, b := short, film
	b.Votes = 15
	list = []Candidate{a, b}
	preferKnownNamesake(list, title, 2024)
	if list[1].Score >= list[0].Score {
		t.Error("two obscure films are not settled by votes")
	}
}
