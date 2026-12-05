package model

import "time"

// BlocklistEntry is a chart cleanup archived as broken. It outlives the archived copy, so searches keep
// hiding the chart after the archive is deleted. Key is the normalized artist, name and charter, matched
// as search matches duplicates; ServerID is the connected server that blocklisted it, or empty for this
// device, and is never stored.
type BlocklistEntry struct {
	CreatedAt time.Time `json:"createdAt" ts_type:"string"`
	Key       string    `json:"key"`
	Artist    string    `json:"artist"`
	Name      string    `json:"name"`
	Charter   string    `json:"charter"`
	Reason    string    `json:"reason"`
	ServerID  string    `json:"serverID,omitempty"`
}

// Blocklist is every blocklisted chart: this device's and each connected server's, newest first.
type Blocklist struct {
	Entries []*BlocklistEntry `json:"entries"`
	// Unavailable names the servers whose blocklist couldn't be loaded.
	Unavailable []string `json:"unavailable,omitempty"`
}

// SongKey identifies a chart across sources and libraries, as duplicates and the blocklist match it; an
// empty charter matches the song whoever charted it. Normalized metadata holds only letters and digits,
// so the separator can't be forged by a title. Blocklist rows store it, so its format must not change.
func SongKey(artist string, name string, charter string) string {
	return NormalizeMetadata(artist) + "|" + NormalizeMetadata(name) + "|" + NormalizeMetadata(charter)
}
