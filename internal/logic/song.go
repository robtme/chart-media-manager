package logic

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// albumArtNames lists the candidate album-art filenames, in preference order, found in a song directory.
var albumArtNames = []string{"album.png", "album.jpg", "album.jpeg", "album.webp", "album.gif"}

// iconNames maps song.ini icon codes to the game they come from.
var iconNames = map[string]string{
	"gh1":      "Guitar Hero",
	"gh2":      "Guitar Hero II",
	"gh2dlc":   "Guitar Hero II (DLC)",
	"gh80s":    "Guitar Hero Encore: Rocks the 80s",
	"gh3":      "Guitar Hero III: Legends of Rock",
	"gh3dlc":   "Guitar Hero III (DLC)",
	"ghot":     "Guitar Hero: On Tour",
	"gha":      "Guitar Hero: Aerosmith",
	"ghwt":     "Guitar Hero: World Tour",
	"ghwtdlc":  "Guitar Hero: World Tour (DLC)",
	"ghotd":    "Guitar Hero: On Tour - Decades",
	"ghotmh":   "Guitar Hero: On Tour - Modern Hits",
	"ghm":      "Guitar Hero: Metallica",
	"ghmdlc":   "Guitar Hero: Metallica (DLC)",
	"ghsh":     "Guitar Hero: Smash Hits",
	"gh5":      "Guitar Hero 5",
	"gh5dlc":   "Guitar Hero 5 (DLC)",
	"bh":       "Band Hero",
	"bh2":      "Band Hero 2",
	"bhdlc":    "Band Hero (DLC)",
	"ghvh":     "Guitar Hero: Van Halen",
	"ghwor":    "Guitar Hero: Warriors of Rock",
	"ghwordlc": "Guitar Hero: Warriors of Rock (DLC)",
	"ghl":      "Guitar Hero Live",
	"ghtv":     "Guitar Hero TV",
	"rb1":      "Rock Band",
	"rb1dlc":   "Rock Band (DLC)",
	"rb2":      "Rock Band 2",
	"rb2dlc":   "Rock Band 2 (DLC)",
	"rb3":      "Rock Band 3",
	"rb3dlc":   "Rock Band 3 (DLC)",
	"rb4":      "Rock Band 4",
	"rb4dlc":   "Rock Band 4 (DLC)",
	"gdrb":     "Green Day: Rock Band",
	"lrb":      "LEGO Rock Band",
	"rbb":      "Rock Band Blitz",
	"tbrb":     "The Beatles: Rock Band",
	"tbrbdlc":  "The Beatles: Rock Band (DLC)",
	"rbn":      "Rock Band Network",
}

// DefaultCloneHeroPath is where Clone Hero keeps its songs by default on this OS.
func DefaultCloneHeroPath() string {
	home, _ := os.UserHomeDir()

	switch runtime.GOOS {
	case goosWindows:
		return filepath.Join(home, "Documents", "Clone Hero", "Songs")
	case goosDarwin:
		return filepath.Join(home, "Downloads", "Clone Hero", "Songs")
	default:
		return filepath.Join(home, ".clonehero", "Songs")
	}
}

// FindSongByID finds a song. Its directory is left as stored, relative to its library or archive.
func (s *Service) FindSongByID(ctx context.Context, id string) (*model.Song, error) {
	var song *model.Song

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		song, err = tx.FindSongByID(ctx, id)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find song: %w", err)
	}

	return song, nil
}

// GetIconNames returns the game each song.ini icon code stands for.
func (s *Service) GetIconNames() map[string]string {
	return iconNames
}

// deleteSongRow deletes a song's row and its folder.
func (s *Service) deleteSongRow(ctx context.Context, library *model.Library, song *model.Song) error {
	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.DeleteSong(ctx, song.ID)
	}); err != nil {
		return fmt.Errorf("delete song: %w", err)
	}

	if song.Directory == "" {
		return nil
	}

	dir, err := songAbsDir(library, song)
	if err != nil {
		return err
	}

	// The row is already gone, so report a failed removal; the user expects the files gone too.
	if err = removeSongDir(library, dir); err != nil {
		return fmt.Errorf("remove song directory from disk: %w", err)
	}

	return nil
}

// localSongArt returns a song's art from its folder as a data URL, or "" when it has none.
func (s *Service) localSongArt(library *model.Library, song *model.Song) (string, error) {
	dir, err := songAbsDir(library, song)
	if err != nil {
		return "", err
	}

	path := songAlbumArtPath(dir)
	if path == "" {
		return "", nil
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("stat album art: %w", err)
	}

	// The key carries the file's size and modified time, so replaced art is re-read without a TTL.
	key := fmt.Sprintf("local:%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())

	return s.cachedArt(key, 0, func() (string, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read album art: %w", err)
		}

		return fmt.Sprintf("data:%s;base64,%s", http.DetectContentType(data), base64.StdEncoding.EncodeToString(data)), nil
	})
}

// prettyIconName returns the game an icon code stands for.
func prettyIconName(icon string) string {
	if name, exists := iconNames[strings.ToLower(icon)]; exists {
		return name
	}

	if icon == "" {
		return "Unknown"
	}

	return icon
}

// removeSongDir deletes a song folder, refusing anything not strictly inside the library or its
// archive so a bad directory value can never delete either root.
func removeSongDir(library *model.Library, dir string) error {
	absDir, err := absClean(dir)
	if err != nil {
		return err
	}

	archivePath, err := getArchivePath(library)
	if err != nil {
		return err
	}

	for _, root := range []string{library.Path, archivePath} {
		if root == "" {
			continue
		}

		absRoot, err := absClean(root)
		if err != nil {
			return err
		}

		if absDir != absRoot && isWithin(absRoot, absDir) {
			if err = os.RemoveAll(absDir); err != nil {
				return fmt.Errorf("remove directory: %w", err)
			}

			return nil
		}
	}

	return fmt.Errorf("refusing to delete %s: not inside the library or its archive", absDir)
}

// setRowAllowlisted sets whether cleanup must never archive a song row in library.
func (s *Service) setRowAllowlisted(ctx context.Context, library *model.Library, songID string, allowlisted bool) error {
	song, err := s.librarySong(ctx, library, songID)
	if err != nil {
		return err
	}

	song.Allowlisted = allowlisted

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateSong(ctx, song)
	}); err != nil {
		return fmt.Errorf("set song allowlisted: %w", err)
	}

	return nil
}

// songAlbumArtPath finds the album art image in a song folder, matching names case-insensitively, and
// returns "" when there is none.
func songAlbumArtPath(dir string) string {
	for _, name := range albumArtNames {
		if path, ok := findFold(dir, name); ok {
			return path
		}
	}

	return ""
}

// songRows finds a library's song rows (archived or active ones, or both when archived is nil), with
// absolute directories and parsed instruments.
func (s *Service) songRows(ctx context.Context, libraryID string, archived *bool) ([]*model.Song, error) {
	var library *model.Library
	var songs []*model.Song

	if err := s.db.CommitRead(ctx, func(tx domain.ReadTX) (err error) {
		if library, err = tx.FindLibraryByID(ctx, libraryID); err != nil {
			return err
		}

		songs, err = tx.FindSongsByLibraryID(ctx, libraryID, archived)

		return err
	}); err != nil {
		return nil, fmt.Errorf("find songs: %w", err)
	}

	for _, song := range songs {
		if song.RawInstruments != "" && song.RawInstruments != "{}" {
			if err := json.Unmarshal([]byte(song.RawInstruments), &song.Instruments); err != nil {
				return nil, fmt.Errorf("unmarshal song instruments: %w", err)
			}
		}

		dir, err := songAbsDir(library, song)
		if err != nil {
			return nil, err
		}

		song.Directory = dir
		song.CanGenerate = lacksDifficulties(song)
	}

	return songs, nil
}

// updateSongINI writes the song's editable metadata back to its song.ini.
func updateSongINI(iniPath string, song *model.Song) error {
	cfg, err := loadSongINI(iniPath)
	if err != nil {
		return err
	}

	section := songSection(cfg)

	// Ordered so keys a chart lacks are appended in a stable, conventional order.
	for _, kv := range [][2]string{
		{"name", song.Name},
		{"artist", song.Artist},
		{"album", song.Album},
		{"genre", song.Genre},
		{"year", song.Year},
		{"charter", song.Charter},
		{"icon", song.Icon},
	} {
		// Don't add empty keys the chart never had; clearing a key that exists is still saved.
		if kv[1] != "" || iniKey(section, kv[0]) != nil {
			setINIValue(section, kv[0], kv[1])
		}
	}

	return saveSongINI(cfg, iniPath)
}

// updateSongRow saves edit's metadata to a song row in library and its song.ini.
func (s *Service) updateSongRow(ctx context.Context, library *model.Library, edit *model.Song) error {
	song, err := s.librarySong(ctx, library, edit.ID)
	if err != nil {
		return err
	}

	song.Name, song.Artist, song.Album, song.Genre = edit.Name, edit.Artist, edit.Album, edit.Genre
	song.Year, song.Charter, song.Icon = edit.Year, edit.Charter, edit.Icon

	dir, err := songAbsDir(library, song)
	if err != nil {
		return err
	}

	iniPath, _ := findFold(dir, songINI)

	if err = updateSongINI(iniPath, song); err != nil {
		return fmt.Errorf("update song.ini: %w", err)
	}

	if err = s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		return tx.UpdateSong(ctx, song)
	}); err != nil {
		return fmt.Errorf("update database: %w", err)
	}

	return nil
}
