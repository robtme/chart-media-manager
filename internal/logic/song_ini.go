package logic

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/archive"
	"gopkg.in/ini.v1"
)

// iniOptions reads song.ini files as charters write them: unrecognizable lines are skipped, and a # or
// ; in a value is kept instead of starting a comment, which would truncate the value and save it
// backtick-quoted.
var iniOptions = ini.LoadOptions{SkipUnrecognizableLines: true, IgnoreInlineComment: true}

// iniKey returns a song.ini key regardless of its case (name, Name, NAME all appear in the wild), or
// nil. Writes must go through it too, or an edit adds a second key that reads never see.
func iniKey(section *ini.Section, name string) *ini.Key {
	for _, key := range section.Keys() {
		if strings.EqualFold(key.Name(), name) {
			return key
		}
	}

	return nil
}

// iniValue reads a song.ini key regardless of its case.
func iniValue(section *ini.Section, name string) string {
	if key := iniKey(section, name); key != nil {
		return key.Value()
	}

	return ""
}

// loadSongINI reads a song.ini the way charters write them (see iniOptions).
func loadSongINI(path string) (*ini.File, error) {
	cfg, err := ini.LoadSources(iniOptions, path)
	if err != nil {
		return nil, fmt.Errorf("load song.ini: %w", err)
	}

	return cfg, nil
}

// saveSongINI writes cfg to path through a temporary file, so a crash never leaves a truncated song.ini.
func saveSongINI(cfg *ini.File, path string) error {
	var buf bytes.Buffer
	if _, err := cfg.WriteTo(&buf); err != nil {
		return fmt.Errorf("encode song.ini: %w", err)
	}

	// writeFileAtomic keeps an existing file's mode, so a new song.ini is created with the song files' mode first.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, archive.FileMode)
	if err == nil {
		err = f.Close()
	}

	if err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("create song.ini: %w", err)
	}

	if err = writeFileAtomic(path, buf.Bytes()); err != nil {
		return fmt.Errorf("save song.ini: %w", err)
	}

	return nil
}

// setINIValue sets a song.ini key through iniKey, adding it only when no casing of it exists.
func setINIValue(section *ini.Section, name string, value string) {
	if key := iniKey(section, name); key != nil {
		key.SetValue(value)
	} else {
		section.Key(name).SetValue(value)
	}
}

// songSection returns the section holding a song.ini's metadata: [song] in any case, else the
// default section when the file has no header, else a new [song].
func songSection(cfg *ini.File) *ini.Section {
	for _, section := range cfg.Sections() {
		if strings.EqualFold(section.Name(), "song") && len(section.Keys()) > 0 {
			return section
		}
	}

	if section := cfg.Section(ini.DefaultSection); len(section.Keys()) > 0 {
		return section
	}

	return cfg.Section("song")
}
