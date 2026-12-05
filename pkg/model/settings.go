package model

// InstrumentRequirement is a difficulty a song must chart for an instrument.
type InstrumentRequirement struct {
	Instrument    string `json:"instrument"`
	MinDifficulty string `json:"minDifficulty"`
}

// Settings are the app's user-editable settings. The embedded CleanupSettings stay flat in JSON.
type Settings struct {
	CleanupSettings

	FolderOrganizationPattern string `json:"folderOrganizationPattern"`
	LogLevel                  string `json:"logLevel"`
	Theme                     string `json:"theme"`
	// ServerToken is the admin token the headless `serve` command accepts.
	ServerToken            string `json:"serverToken"`
	AutoPaginateThreshold  int    `json:"autoPaginateThreshold"`
	MaxDownloadConcurrency int    `json:"maxDownloadConcurrency"`
	DeleteCrowdFiles       bool   `json:"deleteCrowdFiles"`
	DeleteVideoFiles       bool   `json:"deleteVideoFiles"`
	// ShrinkAlbumArt shrinks album art larger than the 1024x1024 official charts use.
	ShrinkAlbumArt bool `json:"shrinkAlbumArt"`
	// GenerateDifficulties generates the lower difficulties an inbound song's chart lacks from its Expert.
	GenerateDifficulties  bool `json:"generateDifficulties"`
	OrganizeAutomatically bool `json:"organizeAutomatically"`
}

// CleanupSettings are the settings that decide what a cleanup archives. A client sends them with a
// server library's cleanup so the server judges songs by the client's rules. How files are tidied
// (folder layout, extra-file deletion) stays the server's call, so clients with different preferences
// can't keep rearranging a shared library.
type CleanupSettings struct {
	CharterRankings map[string]int `json:"charterRankings"`
	IconRankings    map[string]int `json:"iconRankings"`
	// MinBitrates maps an audio codec ("vorbis", "opus", "mp3", "wav") to its minimum
	// acceptable bitrate in kbps. A missing or zero entry disables the gate for that codec.
	MinBitrates map[string]int `json:"minBitrates"`
	// IdenticalNotesIgnored lists instruments whose difficulties may share identical notes without the
	// song being archived as invalid.
	IdenticalNotesIgnored []string                `json:"identicalNotesIgnored"`
	MinRequirements       []InstrumentRequirement `json:"minRequirements"`
}

// Cleanup returns a copy of the settings' cleanup rules.
func (s *Settings) Cleanup() *CleanupSettings {
	cleanup := s.CleanupSettings

	return &cleanup
}

// WithCleanup returns a copy of the settings with cleanup's rules in place of its own, or the settings
// unchanged when cleanup is nil.
func (s *Settings) WithCleanup(cleanup *CleanupSettings) *Settings {
	if cleanup == nil {
		return s
	}

	merged := *s
	merged.CleanupSettings = *cleanup

	return &merged
}

// DefaultSettings returns the settings a new install starts with.
//
//nolint:mnd // Default rankings and limits.
func DefaultSettings() Settings {
	return Settings{
		AutoPaginateThreshold: 200,
		CharterRankings: map[string]int{
			"harmonix":  199,
			"neversoft": 200,
		},
		IconRankings: map[string]int{
			// Guitar Hero.
			"gh1":      201,
			"gh2":      202,
			"gh2dlc":   202,
			"gh80s":    203,
			"gh3":      204,
			"gh3dlc":   204,
			"ghot":     205,
			"gha":      206,
			"ghwt":     -50,
			"ghwtdlc":  -50,
			"ghotd":    208,
			"ghotmh":   209,
			"ghm":      210,
			"ghmdlc":   210,
			"ghsh":     211,
			"gh5":      212,
			"gh5dlc":   212,
			"bh":       214,
			"bh2":      215,
			"bhdlc":    214,
			"ghvh":     216,
			"ghwor":    217,
			"ghwordlc": 217,
			"ghl":      -100,
			"ghtv":     -100,

			// Rock Band.
			"rb1":     100,
			"rb1dlc":  100,
			"rb2":     101,
			"rb2dlc":  101,
			"rb3":     102,
			"rb3dlc":  102,
			"rb4":     103,
			"rb4dlc":  103,
			"gdrb":    104,
			"lrb":     105,
			"rbb":     106,
			"tbrb":    107,
			"tbrbdlc": 107,
			"rbn":     101,
		},
		IdenticalNotesIgnored: []string{},
		// Also applies to installs that never saved minBitrates. An entry of 0 turns the gate off for that codec.
		MinBitrates:     map[string]int{"mp3": 128, "opus": 70, "vorbis": 128},
		MinRequirements: []InstrumentRequirement{},
		// Songs stay in the download folder, by artist then album; organizing skips an empty album, so a
		// single lands in its artist's folder.
		GenerateDifficulties:      true,
		FolderOrganizationPattern: DownloadFolder + "/{artist}/{album}/{name}",
		LogLevel:                  "warn",
		// Downloads and conversions are CPU and disk-heavy.
		MaxDownloadConcurrency: 2,
		Theme:                  "system",
		ShrinkAlbumArt:         true,
	}
}
