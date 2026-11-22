package organizer

import (
	"fmt"
	"path/filepath"
	"strings"
)

// The naming rules below reproduce the library's existing convention, so new
// titles sit next to old ones without a migration:
//
//	Movies  Title (Year)/Title (Year).ext
//	Shows   Show (Year)/Season N/Show - S01E02 - Title.ext
//
// Names are transliterated to ASCII (ä -> ae). A colon becomes "-" in movie
// names and a space in show names. Scripts without a Latin form are kept.

var asciiMap = map[rune]string{
	'ä': "ae", 'ö': "oe", 'ü': "ue", 'Ä': "Ae", 'Ö': "Oe", 'Ü': "Ue", 'ß': "ss",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'À': "A", 'Á': "A", 'Â': "A", 'Ã': "A", 'Å': "A", 'Ā': "A",
	'æ': "ae", 'Æ': "Ae", 'œ': "oe", 'Œ': "Oe", 'ø': "o", 'Ø': "O",
	'ç': "c", 'ć': "c", 'č': "c", 'Ç': "C", 'Ć': "C", 'Č': "C",
	'ď': "d", 'đ': "d", 'ð': "d", 'Ď': "D", 'Đ': "D", 'Ð': "D",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'È': "E", 'É': "E", 'Ê': "E", 'Ë': "E", 'Ē': "E",
	'ğ': "g", 'Ğ': "G",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ī': "i", 'ı': "i", 'Ì': "I", 'Í': "I", 'Î': "I", 'Ï': "I", 'İ': "I",
	'ł': "l", 'Ł': "L",
	'ñ': "n", 'ń': "n", 'ň': "n", 'Ñ': "N", 'Ń': "N",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ō': "o", 'ő': "o", 'Ò': "O", 'Ó': "O", 'Ô': "O", 'Õ': "O", 'Ō': "O",
	'ř': "r", 'Ř': "R",
	'ś': "s", 'š': "s", 'ş': "s", 'Ś': "S", 'Š': "S", 'Ş': "S",
	'ť': "t", 'ţ': "t", 'Ť': "T",
	'ù': "u", 'ú': "u", 'û': "u", 'ū': "u", 'ů': "u", 'ű': "u", 'Ù': "U", 'Ú': "U", 'Û': "U", 'Ū': "U",
	'ý': "y", 'ÿ': "y", 'Ý': "Y",
	'ź': "z", 'ż': "z", 'ž': "z", 'Ź': "Z", 'Ż': "Z", 'Ž': "Z",
	'–': "", '—': "", '‐': "-", '‑': "-", '’': "'", '‘': "'", '“': "", '”': "", '„': "",
	'…': "...", '\u00a0': " ", '½': "12", '⅓': "13", '¼': "14", '¾': "34", '²': "2", '³': "3",
}

// ASCIIName transliterates a title.
func ASCIIName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if v, ok := asciiMap[r]; ok {
			b.WriteString(v)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func safeName(s, colon string) string {
	s = ASCIIName(s)
	if colon == "-" {
		s = strings.ReplaceAll(s, ": ", " - ")
	}
	s = strings.ReplaceAll(s, ":", colon)
	s = strings.NewReplacer("/", " ", "\\", " ", "?", "", "*", "", "\"", "", "<", "", ">", "", "|", "").Replace(s)
	s = strings.ReplaceAll(s, "()", "")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// MovieBase is the folder and file stem of a movie.
func MovieBase(title string, year int) string {
	name := safeName(title, "-")
	if year > 0 {
		return fmt.Sprintf("%s (%d)", name, year)
	}
	return name
}

// ShowFolder is a show's folder name.
func ShowFolder(title string, year int) string {
	name := safeName(title, " ")
	if year > 0 {
		return fmt.Sprintf("%s (%d)", name, year)
	}
	return name
}

// SeasonFolder is a season's folder name; season 0 holds the specials.
func SeasonFolder(season int) string {
	if season == 0 {
		return "Specials"
	}
	return fmt.Sprintf("Season %d", season)
}

// EpisodeBase is an episode's file stem. A file holding several episodes
// repeats the code and joins the titles.
func EpisodeBase(show string, season, episode, end int, titles []string) string {
	codes := []string{fmt.Sprintf("S%02dE%02d", season, episode)}
	for e := episode + 1; e <= end; e++ {
		codes = append(codes, fmt.Sprintf("S%02dE%02d", season, e))
	}
	name := safeName(show, " ") + " - " + strings.Join(codes, " ")
	var clean []string
	for _, t := range titles {
		if t = safeName(t, " "); t != "" {
			clean = append(clean, t)
		}
	}
	if len(clean) > 0 {
		name += " - " + strings.Join(clean, " - ")
	}
	// A file stem never ends in a dot ("Flucht aus L.A." -> "Flucht aus L.A").
	return strings.TrimRight(name, " .")
}

// MovieTarget is a movie's path relative to the library root.
func MovieTarget(title string, year int, source string) string {
	base := MovieBase(title, year)
	return filepath.Join(base, base+strings.ToLower(filepath.Ext(source)))
}
