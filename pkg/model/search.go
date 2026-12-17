package model

import (
	"slices"
	"strings"
)

// Source is a site charts are searched on and downloaded from.
type Source string

const (
	SourceChorus      Source = "Chorus"
	SourceRhythmVerse Source = "RhythmVerse"
)

// DuplicateKind says how a search result matches a song already in the library.
type DuplicateKind string

const (
	DuplicateExact   DuplicateKind = "exact"
	DuplicatePartial DuplicateKind = "partial"
)

// Listing is one place a chart can be downloaded from.
type Listing struct {
	Source   Source `json:"source"`
	SourceID string `json:"sourceID"`
	// MD5 is the chart's hash on Chorus, which names its mirror's copy; empty elsewhere.
	MD5 string `json:"md5"`

	DownloadFormat string `json:"downloadFormat"`
	DownloadURL    string `json:"downloadURL"`
	// HostURL is the charter's own copy of the chart on its file host (Google Drive, MEGA...), recorded in
	// song.ini so the chart can be fetched without the source; empty when unknown.
	HostURL string `json:"hostURL,omitempty"`
}

// SearchResult is one chart found by a search, normalized across sources.
type SearchResult struct {
	// Instruments contains a map of instrument name to a slice of difficulties.
	Instruments map[string][]string `json:"instruments"`

	// Listings are every place the chart can be downloaded from, the one ranked best first; a download
	// tries them in order.
	Listings []Listing `json:"listings"`

	Artist  string `json:"artist"`
	Title   string `json:"title"`
	Album   string `json:"album"`
	Charter string `json:"charter"`
	Icon    string `json:"icon,omitempty"`
	Reason  string `json:"reason"`

	// AlbumArtURL is the chart's album art on the source's site; empty when it has none.
	AlbumArtURL string `json:"albumArtURL,omitempty"`

	// Downloads is how often the chart was downloaded across its listings; Chorus doesn't count them.
	Downloads int `json:"downloads"`

	// ManualDownloadURL is a page the user has to open in a browser, for hosts that can't be automated.
	ManualDownloadURL string `json:"manualDownloadURL,omitempty"`

	Duplicate DuplicateKind `json:"duplicate"`
	// Blocked is why cleanup archived this chart as broken; empty when it didn't.
	Blocked    string `json:"blocked"`
	SongLength int    `json:"songLength"`

	// Others are the song's other charts, best first, when this is the one recommended among them.
	Others []SearchResult `json:"others,omitempty"`

	SourcePriority int `json:"sourcePriority"`

	// SortValue orders versions of a song, newest highest.
	SortValue int64 `json:"sortValue"`

	MatchesRequirements bool `json:"matchesRequirements"`
	IsUnknown           bool `json:"isUnknown"`

	// DirectDownload is false when the user must download the song manually.
	DirectDownload bool `json:"directDownload"`
}

// SearchResponse is one page of search results.
type SearchResponse struct {
	Results []SearchResult `json:"results"`
	Found   int            `json:"found"`
	// Pages is how many pages the search spans.
	Pages int `json:"pages"`
	// Unavailable names the sources that failed, so the results come only from the others.
	Unavailable []string `json:"unavailable,omitempty"`
}

// UniqueArtists returns artists alphabetically, leaving out repeats and blanks. Lists built from
// streaming services offer artists to search for, never single songs: song searches rarely find the chart.
func UniqueArtists(artists []string) []string {
	seen := make(map[string]bool, len(artists))
	unique := make([]string, 0, len(artists))

	for _, artist := range artists {
		key := NormalizeMetadata(artist)
		if key == "" {
			key = strings.ToLower(artist)
		}

		if artist != "" && !seen[key] {
			seen[key] = true
			unique = append(unique, artist)
		}
	}

	slices.SortFunc(unique, func(a string, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})

	return unique
}

// SearchRequest is a chart search: free text, or the advanced fields, which match exactly.
type SearchRequest struct {
	Query  string `json:"query"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	// AlbumSlug is a RhythmVerse album picked from its album search, matched in place of Album there.
	AlbumSlug string `json:"albumSlug"`
	Charter   string `json:"charter"`
	// Sources limits the search to these sources (SourceChorus, SourceRhythmVerse); empty means all.
	Sources []Source `json:"sources"`
}

// Searches reports whether the request includes source.
func (r *SearchRequest) Searches(source Source) bool {
	return len(r.Sources) == 0 || slices.Contains(r.Sources, source)
}

// SearchScope is the app state a search carries alongside the source's own request: the library
// results are checked against for duplicates, and which page to fetch.
type SearchScope struct {
	LibraryID string `json:"libraryID"`
	Page      int    `json:"page"`
}
