package archive

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// maxExtBytes is the longest extension SafeName keeps when it shortens a name.
	maxExtBytes = 16
	// maxNameBytes keeps a name under the 255 byte limit of common filesystems, with room for a suffix.
	maxNameBytes = 200
)

var reservedWindowsNames = map[string]bool{
	"AUX": true, "CON": true, "NUL": true, "PRN": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

// SafeName turns untrusted text (song metadata, remote file names) into a single path segment that
// is valid on every OS and can never climb out of its parent.
func SafeName(part string) string {
	// Accents are stripped so names stay typeable and compare equal across filesystems' normal forms;
	// invalid bytes go first so they can't be mistaken for accents.
	sanitized := model.StripAccents(strings.ToValidUTF8(part, ""))

	// Characters Windows forbids in names, plus control characters.
	illegalChars := ":*?\"<>|/\\"
	var sb strings.Builder

	for _, r := range sanitized {
		if r < 32 || strings.ContainsRune(illegalChars, r) {
			continue
		}

		sb.WriteRune(r)
	}

	// Trailing dots and spaces are invalid on Windows, and trimming them also turns "." and ".."
	// into "", so a metadata value can never become a path that leaves its parent.
	sanitized = strings.TrimRight(strings.TrimSpace(truncateName(sb.String())), ". ")

	// Windows reserves these device names regardless of extension (CON, CON.txt).
	if base, _, _ := strings.Cut(sanitized, "."); reservedWindowsNames[strings.ToUpper(base)] {
		sanitized = fmt.Sprintf("%s_%s", base, sanitized[len(base):])
	}

	return sanitized
}

// truncateName shortens name to maxNameBytes on a rune boundary, keeping a short extension.
func truncateName(name string) string {
	if len(name) <= maxNameBytes {
		return name
	}

	ext := filepath.Ext(name)
	if len(ext) > maxExtBytes {
		ext = ""
	}

	end := maxNameBytes - len(ext)
	for !utf8.RuneStart(name[end]) {
		end--
	}

	return name[:end] + ext
}
