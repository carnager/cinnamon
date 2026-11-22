// Package organizer turns downloads into library titles: it works out what a
// download is, matches it, and plans the names it would get in the library.
//
// Originals are never modified. This package only reads the download folders.
package organizer

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Parsed is what a release or file name says about itself.
type Parsed struct {
	Title      string `json:"title"`
	Year       int    `json:"year,omitempty"`
	HasEpisode bool   `json:"hasEpisode,omitempty"`
	Season     int    `json:"season,omitempty"`
	Episode    int    `json:"episode,omitempty"`
	EpisodeEnd int    `json:"episodeEnd,omitempty"`
	SeasonPack bool   `json:"seasonPack,omitempty"`
	SeasonEnd  int    `json:"seasonEnd,omitempty"`
}

var (
	reSxxEyy   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s(\d{1,2})[ ._-]?e(\d{1,4})(?:[ ._-]?-?[ ._-]?(?:s\d{1,2})?e(\d{1,4}))?`)
	reNxNN     = regexp.MustCompile(`(?i)(?:^|[^0-9a-z])(\d{1,2})x(\d{2,3})(?:$|[^0-9a-z])`)
	reSeasonTo = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:seasons?|staffeln?)[ ._]*(\d{1,2})[ ._]*(?:to|bis|-)[ ._]*(\d{1,2})(?:$|[^0-9])`)
	reSeason   = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(?:s|season[ ._]?|staffel[ ._]?)(\d{1,2})(?:[-._ ]{0,2}s(\d{1,2}))?(?:$|[^0-9a-z])`)
	reFolge    = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:folge|episode|ep)[ ._-]?(\d{1,4})(?:$|[^0-9])`)
	reTech     = regexp.MustCompile(`(?i)[._ \[(-](german|deutsch|dl|ml|dubbed|subbed|ac3d?|eac3|dts\w*|truehd|atmos|aac|\d{3,4}p|uhd|4k|web|webrip|web-?dl|bdrip|bluray|brrip|dvdrip|dvd|hdtv|hdrip|tvrip|remux|x26[45]|h\.?26[45]|hevc|xvid|avc|repack|proper|internal|extended|unrated|remastered|directors?.cut|uncut|uncensored|complete|komplett)(?:[._ \])-]|$)`)
	reSeps     = regexp.MustCompile(`[._]+`)
	reSpaces   = regexp.MustCompile(`\s+`)
)

func cleanTitle(s string) string {
	s = reSeps.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.Trim(s, " -[]()")
}

// years returns the positions of plausible release years. A range such as
// 2022-2023 is a sports season or similar, not a release year.
func years(s string) [][2]int {
	var out [][2]int
	for i := 0; i < len(s); {
		if s[i] < '0' || s[i] > '9' {
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j-i == 4 {
			y, _ := strconv.Atoi(s[i:j])
			isRange := (j+4 < len(s) && s[j] == '-' && isDigits(s[j+1:j+5])) || (i >= 5 && s[i-1] == '-' && isDigits(s[i-5:i-1]))
			next := byte(0)
			if j < len(s) {
				next = s[j] | 0x20
			}
			if y >= 1920 && y <= 2039 && next != 'p' && next != 'x' && !isRange {
				out = append(out, [2]int{i, y})
			}
		}
		i = j
	}
	return out
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// ParseEpisode finds an explicit season/episode marker.
func ParseEpisode(name string) (season, episode, end, at int, ok bool) {
	if m := reSxxEyy.FindStringSubmatchIndex(name); m != nil {
		season, _ = strconv.Atoi(name[m[2]:m[3]])
		episode, _ = strconv.Atoi(name[m[4]:m[5]])
		if m[6] >= 0 {
			end, _ = strconv.Atoi(name[m[6]:m[7]])
			if end <= episode {
				end = 0
			}
		}
		return season, episode, end, m[0], true
	}
	if m := reNxNN.FindStringSubmatchIndex(name); m != nil {
		season, _ = strconv.Atoi(name[m[2]:m[3]])
		episode, _ = strconv.Atoi(name[m[4]:m[5]])
		// "5.1x264" is an audio layout next to a codec.
		if episode != 264 && episode != 265 {
			return season, episode, 0, m[0], true
		}
	}
	return 0, 0, 0, 0, false
}

// ParseName reads one release, folder or file name.
func ParseName(raw string) Parsed {
	name := raw
	if ext := filepath.Ext(name); len(ext) >= 3 && len(ext) <= 5 && isVideoExt(ext) {
		name = strings.TrimSuffix(name, ext)
	}
	var p Parsed
	stop := -1
	if s, e, end, at, ok := ParseEpisode(name); ok {
		p.HasEpisode, p.Season, p.Episode, p.EpisodeEnd = true, s, e, end
		stop = at
	} else if m := reSeasonTo.FindStringSubmatchIndex(name); m != nil {
		p.SeasonPack = true
		p.Season, _ = strconv.Atoi(name[m[2]:m[3]])
		p.SeasonEnd, _ = strconv.Atoi(name[m[4]:m[5]])
		stop = m[0]
	} else if m := reSeason.FindStringSubmatchIndex(name); m != nil {
		p.SeasonPack = true
		p.Season, _ = strconv.Atoi(name[m[2]:m[3]])
		if m[4] >= 0 {
			p.SeasonEnd, _ = strconv.Atoi(name[m[4]:m[5]])
		}
		stop = m[0]
	}
	tech := len(name)
	if m := reTech.FindStringIndex(name); m != nil {
		tech = m[0]
	}
	limit := tech
	if stop >= 0 && stop < limit {
		limit = stop
	}
	// The release year is the last one before the technical tags, so
	// "Blade.Runner.2049.2017" is a 2017 film and not a 2049 one. A leading
	// number is the title itself ("2012.2009").
	yearAt := -1
	for _, y := range years(name[:min(tech, len(name))]) {
		if y[0] > 0 && y[0] <= limit {
			yearAt, p.Year = y[0], y[1]
		}
	}
	end := limit
	if yearAt >= 0 && yearAt < end {
		end = yearAt
	}
	p.Title = cleanTitle(name[:end])
	return p
}

// FolgeNumber reads "Folge 5" style numbering, which has no season.
func FolgeNumber(name string) (int, bool) {
	m := reFolge.FindStringSubmatch(name)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil
}
