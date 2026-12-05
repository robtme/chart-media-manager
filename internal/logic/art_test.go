package logic

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writePNG(t *testing.T, path string, w int, h int, c color.Color) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
}

func decodeArt(t *testing.T, art string) image.Image {
	t.Helper()

	_, encoded, ok := strings.Cut(art, ";base64,")
	if !strings.HasPrefix(art, "data:image/jpeg;") || !ok {
		t.Fatalf("art = %.40q, want a JPEG data URL", art)
	}

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}

	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

// Oversized art shrinks in place, keeping its format and permissions; art within the limit is untouched.
func TestShrinkAlbumArt(t *testing.T) {
	dir := t.TempDir()
	big, small := filepath.Join(dir, "album.png"), filepath.Join(dir, "small.png")

	writePNG(t, big, 2000, 1000, color.RGBA{R: 200, A: 255})
	writePNG(t, small, 100, 100, color.RGBA{G: 200, A: 255})

	if err := os.Chmod(big, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name         string
		path         string
		shrunk       bool
		wantW, wantH int
	}{
		{name: "large art shrinks", path: big, shrunk: true, wantW: 512, wantH: 256},
		{name: "small art is kept", path: small, wantW: 100, wantH: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shrunk, err := shrinkAlbumArt(tt.path, 512)
			if err != nil || shrunk != tt.shrunk {
				t.Fatalf("shrinkAlbumArt(%s) = %v, %v; want %v", tt.path, shrunk, err, tt.shrunk)
			}

			data, err := os.ReadFile(tt.path)
			if err != nil {
				t.Fatal(err)
			}

			config, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || format != "png" || config.Width != tt.wantW || config.Height != tt.wantH {
				t.Errorf("%s is %s %dx%d (%v), want png %dx%d", tt.path, format, config.Width, config.Height, err, tt.wantW, tt.wantH)
			}
		})
	}

	if info, err := os.Stat(big); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o644) {
		t.Errorf("shrunk art mode = %v (%v), want it kept at 0644", info.Mode().Perm(), err)
	}

	// JPEG stays JPEG.
	jpg := filepath.Join(dir, "album.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 1024, 1024))

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(jpg, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	if shrunk, err := shrinkAlbumArt(jpg, 512); err != nil || !shrunk {
		t.Fatalf("shrinkAlbumArt(jpg) = %v, %v", shrunk, err)
	}

	data, _ := os.ReadFile(jpg)
	if config, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil || format != "jpeg" || config.Width != 512 {
		t.Errorf("album.jpg is %s %dx%d (%v), want jpeg 512 wide", format, config.Width, config.Height, err)
	}

	t.Run("formats it can not encode are left alone", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "album.gif")

		var buf bytes.Buffer
		if err := gif.Encode(&buf, image.NewPaletted(image.Rect(0, 0, 2000, 1000), palette.Plan9), nil); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}

		if shrunk, err := shrinkAlbumArt(path, 512); err != nil || shrunk {
			t.Fatalf("shrinkAlbumArt(gif) = %v, %v; want false, nil", shrunk, err)
		}

		if got, _ := os.ReadFile(path); !bytes.Equal(got, buf.Bytes()) {
			t.Error("gif changed")
		}
	})
}

func TestCachedArt(t *testing.T) {
	// Album art comes back as a small thumbnail, from the disk cache after the first read, and fresh again
	// once the image is replaced.
	t.Run("thumbnail cache", func(t *testing.T) {
		s, lib := newTestService(t)
		ctx := context.Background()
		dir := filepath.Join(lib.Path, "A")

		writeSong(t, dir, "[song]\nname = Song\nartist = Artist\n")
		writePNG(t, filepath.Join(dir, "album.png"), 600, 400, color.RGBA{R: 255, A: 255})
		writeSong(t, filepath.Join(lib.Path, "B"), "[song]\nname = Bare\nartist = Artist\n")

		if err := s.IndexLibrary(ctx, lib.ID); err != nil {
			t.Fatal(err)
		}

		songs, err := s.FindSongsByLibraryID(ctx, lib.ID, nil)
		if err != nil {
			t.Fatal(err)
		}

		byName := map[string]string{}
		for _, song := range songs {
			byName[song.Name] = song.ID
		}

		art, err := s.GetSongAlbumArt(ctx, lib.ID, byName["Song"])
		if err != nil {
			t.Fatal(err)
		}

		if size := decodeArt(t, art).Bounds().Size(); size.X != artThumbSize || size.Y != 85 {
			t.Fatalf("thumbnail is %v, want %dx85", size, artThumbSize)
		}

		cached, _ := os.ReadDir(s.artDir)
		if len(cached) != 1 {
			t.Fatalf("cache holds %d files, want 1", len(cached))
		}

		if again, _ := s.GetSongAlbumArt(ctx, lib.ID, byName["Song"]); again != art {
			t.Fatal("second read didn't come from the cache")
		}

		// New art (a different size) must not be served from the old entry.
		writePNG(t, filepath.Join(dir, "album.png"), 64, 64, color.RGBA{B: 255, A: 255})

		fresh, err := s.GetSongAlbumArt(ctx, lib.ID, byName["Song"])
		if err != nil || fresh == art {
			t.Fatalf("replaced art still served the old thumbnail (err %v)", err)
		}

		if none, err := s.GetSongAlbumArt(ctx, lib.ID, byName["Bare"]); err != nil || none != "" {
			t.Fatalf("art for a song without any = %q (%v), want empty", none, err)
		}
	})
}

func TestPruneArtCache(t *testing.T) {
	// The first art request of a run sweeps thumbnails nobody has written in a month, keeping recent ones.
	t.Run("sweep", func(t *testing.T) {
		s, _ := newTestService(t)
		old, fresh := filepath.Join(s.artDir, "old"), filepath.Join(s.artDir, "fresh")

		for _, path := range []string{old, fresh} {
			if err := os.WriteFile(path, []byte("art"), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		monthAgo := time.Now().Add(-artCacheMaxAge - time.Hour)
		if err := os.Chtimes(old, monthAgo, monthAgo); err != nil {
			t.Fatal(err)
		}

		if _, err := s.cachedArt("key", 0, func() (string, error) { return "", nil }); err != nil {
			t.Fatal(err)
		}

		s.background.Wait()

		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Error("the month-old thumbnail survived the sweep")
		}

		if _, err := os.Stat(fresh); err != nil {
			t.Errorf("the recent thumbnail was swept: %v", err)
		}
	})
}

func TestThumbnailDataURL(t *testing.T) {
	// A tiny PNG can declare dimensions whose decode would take gigabytes; it must be dropped unread.
	t.Run("drops oversized art", func(t *testing.T) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
			t.Fatal(err)
		}

		// IHDR's width and height follow the 8-byte signature and the chunk's length and type; its CRC
		// covers the type and data.
		data := buf.Bytes()
		binary.BigEndian.PutUint32(data[16:], 60000)
		binary.BigEndian.PutUint32(data[20:], 60000)
		binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))

		if got := thumbnailDataURL("data:image/png;base64," + base64.StdEncoding.EncodeToString(data)); got != "" {
			t.Fatalf("thumbnailDataURL kept %d bytes of oversized art, want it dropped", len(got))
		}
	})
}
