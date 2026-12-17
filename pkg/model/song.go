package model

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// Song validation errors.
var (
	ErrSongMissingDirectory = errors.New("song: directory is required")
	ErrSongMissingLibraryID = errors.New("song: library id is required")
	ErrSongNoChart          = errors.New("song: generating difficulties needs a notes.chart or notes.mid")
)

// Song is one chart folder in a library.
type Song struct {
	// Instruments contains a map of instrument name to a slice of difficulties.
	// e.g. "Single": ["Easy", "Medium", "Hard", "Expert"].
	Instruments map[string][]string `json:"instruments"`
	ID          string              `json:"id"`
	LibraryID   string              `json:"libraryID"`
	Directory   string              `json:"directory"`
	Artist      string              `json:"artist"`
	Name        string              `json:"name"`
	Album       string              `json:"album"`
	Genre       string              `json:"genre"`
	Year        string              `json:"year"`
	Icon        string              `json:"icon"`
	Charter     string              `json:"charter"`
	// Generated lists the chart sections CMM generated, such as "HardSingle"; song.ini records them so they
	// can be removed or regenerated without touching hand-charted ones.
	Generated []string `json:"generated"`
	// Where the chart was downloaded from, mirrored from song.ini's cmm_download_* keys; empty when unknown.
	// DownloadURL is the charter's own link and DownloadHash the chart's hash on DownloadSource.
	DownloadHash   string `json:"downloadHash"`
	DownloadSource Source `json:"downloadSource"`
	DownloadURL    string `json:"downloadURL"`
	// ChartHash fingerprints the song's notes file, so a shared copy can be checked against its owner's.
	ChartHash string `json:"chartHash"`
	// AudioCodec is the codec of the song's highest-bitrate audio stem ("vorbis", "opus", "mp3", "wav").
	AudioCodec string `json:"audioCodec"`
	// RawInstruments is a JSON representation of Instruments for database storage.
	RawInstruments string `json:"-"`
	// MoveReason is set by a scan to say why the song would be archived.
	MoveReason string `json:"moveReason"`
	// Duplicate is set by a scan when the song would be archived as a worse copy of another.
	Duplicate bool `json:"duplicate,omitempty"`
	// IdenticalNotes is set by a scan: per instrument, the difficulties copied from one another. Cleanup
	// judges it against identicalNotesIgnored, so it isn't stored.
	IdenticalNotes map[string][]string `json:"-"`
	// AudioBitrate is the bitrate (kbps) of that highest-bitrate stem, used for the quality gate.
	AudioBitrate       int  `json:"audioBitrate"`
	HasNotesChart      bool `json:"hasNotesChart"`
	HasNotesMid        bool `json:"hasNotesMid"`
	HasValidDifficulty bool `json:"hasValidDifficulty"`
	// Allowlisted exempts a song from archiving.
	Allowlisted bool `json:"allowlisted"`
	// Archived means the song lives under the library's archive root.
	Archived bool `json:"archived"`
	// AddedAt is when the song joined its library: the download time, or its folder's modified time
	// for songs found by indexing. ts_type tells wails it's the RFC 3339 string time.Time marshals to.
	AddedAt time.Time `json:"addedAt" ts_type:"string"`
	// Downloaded is a transient flag set when listing a remote library's catalog: true if the song
	// already exists locally, false if it's only advertised by the remote and can be downloaded.
	Downloaded bool `json:"downloaded"`
	// CanGenerate is set when listing songs: generating difficulties has something to add.
	CanGenerate bool `json:"canGenerate"`
}

// Validate reports whether the song has the fields required to persist it.
func (s *Song) Validate() error {
	if s.LibraryID == "" {
		return ErrSongMissingLibraryID
	}

	if s.Directory == "" {
		return ErrSongMissingDirectory
	}

	return nil
}

// ScanResults sorts a scan's songs into valid and invalid, and lists those cleanup would archive.
type ScanResults struct {
	ValidSongs     []*Song `json:"validSongs"`
	InvalidSongs   []*Song `json:"invalidSongs"`
	SongsToArchive []*Song `json:"songsToArchive"`
	// Unavailable names the libraries whose server couldn't be reached, so they're missing here.
	Unavailable []string `json:"unavailable,omitempty"`
}

// Merge adds other's results to these.
func (r *ScanResults) Merge(other *ScanResults) {
	r.ValidSongs = append(r.ValidSongs, other.ValidSongs...)
	r.InvalidSongs = append(r.InvalidSongs, other.InvalidSongs...)
	r.SongsToArchive = append(r.SongsToArchive, other.SongsToArchive...)
	r.Unavailable = append(r.Unavailable, other.Unavailable...)
}

// SongFilter narrows a song query. It is applied on top of a library scope.
type SongFilter struct {
	Archived *bool `json:"archived"`

	Search     string `json:"search"`
	Artist     string `json:"artist"`
	Name       string `json:"name"`
	Album      string `json:"album"`
	Genre      string `json:"genre"`
	Year       string `json:"year"`
	Icon       string `json:"icon"`
	Charter    string `json:"charter"`
	Instrument string `json:"instrument"`
	Difficulty string `json:"difficulty"`
}

// Matches reports whether a song passes every field but Archived, which picks the rows listed. Text
// fields match as case-insensitive substrings.
func (f *SongFilter) Matches(song *Song) bool {
	contains := func(value string, term string) bool {
		return strings.Contains(strings.ToLower(value), strings.ToLower(term))
	}

	if f.Search != "" && !slices.ContainsFunc([]string{song.Artist, song.Name, song.Album, song.Genre, song.Year, song.Charter}, func(v string) bool { return contains(v, f.Search) }) {
		return false
	}

	if !contains(song.Artist, f.Artist) || !contains(song.Name, f.Name) || !contains(song.Album, f.Album) ||
		!contains(song.Genre, f.Genre) || !contains(song.Year, f.Year) || !contains(song.Charter, f.Charter) {
		return false
	}

	if f.Icon != "" && !strings.EqualFold(song.Icon, f.Icon) {
		return false
	}

	return f.hasInstrument(song) && f.hasDifficulty(song)
}

func (f *SongFilter) hasDifficulty(song *Song) bool {
	if f.Difficulty == "" {
		return true
	}

	for _, diffs := range song.Instruments {
		if HasDifficulty(diffs, f.Difficulty) {
			return true
		}
	}

	return false
}

func (f *SongFilter) hasInstrument(song *Song) bool {
	if f.Instrument == "" {
		return true
	}

	for inst := range song.Instruments {
		if SameInstrument(inst, f.Instrument) {
			return true
		}
	}

	return false
}

// IngestResult reports what adding songs to a library did. Added counts the new songs that stayed in
// the library; Archived describes each one its cleanup rules archived on arrival ("Artist - Name: reason"),
// and ArchivedReasons holds just the reasons, in the same order.
type IngestResult struct {
	Archived        []string `json:"archived"`
	ArchivedReasons []string `json:"archivedReasons"`
	Failed          []string `json:"failed"`
	Added           int      `json:"added"`
}

// HasDifficulty reports whether difficulties includes difficulty, in any case.
func HasDifficulty(difficulties []string, difficulty string) bool {
	return slices.ContainsFunc(difficulties, func(d string) bool { return strings.EqualFold(d, difficulty) })
}

// SameInstrument reports whether two instrument names mean the same part. Charts and sources name
// instruments differently (Single, guitar), so it matches case-insensitively, then by the name sources
// use.
func SameInstrument(a string, b string) bool {
	return strings.EqualFold(a, b) || SourceInstrumentName(a) == SourceInstrumentName(b)
}

// SourceInstrumentName returns the name Chorus and RhythmVerse use for a chart instrument (Single is
// guitar).
func SourceInstrumentName(chartInstrument string) string {
	switch strings.ToLower(chartInstrument) {
	case "single":
		return "guitar"
	case "doubleguitar":
		return "guitarcoop"
	case "doublebass":
		return "bass"
	case "doublerhythm":
		return "rhythm"
	case "keyboard":
		return "keys"
	case "ghlguitar":
		return "guitarghl"
	case "ghlbass":
		return "bassghl"
	case "ghlcoop":
		return "guitarcoopghl"
	case "ghlrhythm":
		return "rhythmghl"
	}

	return strings.ToLower(chartInstrument)
}

// HideSongPaths blanks songs' directories before they leave the server: clients never use them, and
// they reveal the host's folder layout.
func HideSongPaths(songs ...*Song) {
	for _, song := range songs {
		song.Directory = ""
	}
}
