package logic

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // Decodes GIF album art.
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// artCacheMaxAge is how long a thumbnail can go unwritten before the cache sweep deletes it. Expiry
	// alone only refetches on request, and changed or removed art is never requested again.
	artCacheMaxAge = 30 * 24 * time.Hour
	// artThumbQuality is the thumbnails' JPEG quality.
	artThumbQuality = 85
	// artThumbSize is the longest side of a cached thumbnail in pixels. The app shows art at 40-64px,
	// so this stays sharp on a 2x display while keeping each thumbnail to a few KB.
	artThumbSize = 128
	// maxAlbumArtSide is the longest side album art is shrunk to: official charts' art is 1024x1024, as is
	// much custom art, so only art past that standard is touched.
	maxAlbumArtSide = 1024
	// maxArtPixels bounds the art decoded for a thumbnail. Art can come from another CMM, and a tiny
	// image can declare dimensions whose decode would take gigabytes; real covers are far smaller.
	maxArtPixels = 6000 * 6000
	// remoteArtTTL is how long art fetched from another CMM is reused before it's fetched again.
	remoteArtTTL = 7 * 24 * time.Hour
	// shrunkArtQuality is the JPEG quality album art shrunk in place is saved at: it's what games show.
	shrunkArtQuality = 90
)

// cachedArt returns key's album art thumbnail from the disk cache, or fetches, shrinks and caches it. A
// ttl of 0 never expires, for keys that change when the art does. "No art" is cached too, so songs
// without any aren't asked for again.
func (s *Service) cachedArt(key string, ttl time.Duration, fetch func() (string, error)) (string, error) {
	// Old thumbnails are swept once per run, in the background, the first time art is wanted.
	s.artSweep.Do(func() {
		if s.artDir != "" {
			s.background.Go(func() { s.pruneArtCache(time.Now().Add(-artCacheMaxAge)) })
		}
	})

	path := ""

	if s.artDir != "" {
		sum := sha256.Sum256([]byte(key))
		path = filepath.Join(s.artDir, hex.EncodeToString(sum[:16]))

		if info, err := os.Stat(path); err == nil && (ttl == 0 || time.Since(info.ModTime()) < ttl) {
			if data, err := os.ReadFile(path); err == nil {
				return string(data), nil
			}
		}
	}

	art, err := fetch()
	if err != nil {
		return "", err
	}

	art = thumbnailDataURL(art)

	if path != "" {
		if err = writeFileAtomic(path, []byte(art)); err != nil {
			s.logger.Debug().Err(err).Msg("Failed to cache album art")
		}
	}

	return art, nil
}

// downscale shrinks img so its longest side is maxSide, averaging each block of source pixels. It's
// only run once per image, so per-pixel At calls are fine.
func downscale(img image.Image, maxSide int) *image.RGBA64 {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	dw := max(1, w*maxSide/max(w, h))
	dh := max(1, h*maxSide/max(w, h))
	dst := image.NewRGBA64(image.Rect(0, 0, dw, dh))

	for y := range dh {
		y0, y1 := bounds.Min.Y+y*h/dh, bounds.Min.Y+(y+1)*h/dh

		for x := range dw {
			x0, x1 := bounds.Min.X+x*w/dw, bounds.Min.X+(x+1)*w/dw

			var r, g, b, a, n uint64

			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := img.At(sx, sy).RGBA()
					r, g, b, a, n = r+uint64(cr), g+uint64(cg), b+uint64(cb), a+uint64(ca), n+1
				}
			}

			// Averages of 16-bit channels are 16-bit.
			dst.SetRGBA64(x, y, color.RGBA64{
				R: uint16(r / n), //nolint:gosec // See above.
				G: uint16(g / n), //nolint:gosec // See above.
				B: uint16(b / n), //nolint:gosec // See above.
				A: uint16(a / n), //nolint:gosec // See above.
			})
		}
	}

	return dst
}

// pruneArtCache deletes thumbnails (and temp files from interrupted writes) last written before cutoff.
// Ones still in use are simply made again when next asked for.
func (s *Service) pruneArtCache(cutoff time.Time) {
	entries, err := os.ReadDir(s.artDir)
	if err != nil {
		return
	}

	removed := 0

	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.ModTime().Before(cutoff) {
			if os.Remove(filepath.Join(s.artDir, entry.Name())) == nil {
				removed++
			}
		}
	}

	if removed > 0 {
		s.logger.Debug().Int("removed", removed).Msg("Pruned old album art from the cache")
	}
}

// shrinkAlbumArt shrinks album art whose longest side is over maxSide down to maxSide, re-encoded in its
// own format (PNG at its best compression), and reports whether it did. Art the standard library can't
// encode (GIF, WebP), or past maxArtPixels, is left alone, as is art the re-encode wouldn't make smaller.
func shrinkAlbumArt(path string, maxSide int) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("open album art: %w", err)
	}

	// Only the header is read first: most art is within the limit, and cleanup checks every song's.
	config, format, err := image.DecodeConfig(file)
	_ = file.Close()

	if err != nil || (format != "png" && format != "jpeg") || max(config.Width, config.Height) <= maxSide || config.Width*config.Height > maxArtPixels {
		return false, nil //nolint:nilerr // Art that won't decode is left as it is.
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read album art: %w", err)
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return false, fmt.Errorf("decode album art: %w", err)
	}

	// downscale averages in 16 bits; 8 bits is what the art had, and keeps a PNG from doubling in size.
	scaled := downscale(img, maxSide)
	small := image.NewNRGBA(scaled.Bounds())
	draw.Draw(small, small.Bounds(), scaled, image.Point{}, draw.Src)

	var out bytes.Buffer

	if format == "png" {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, small)
	} else {
		err = jpeg.Encode(&out, small, &jpeg.Options{Quality: shrunkArtQuality})
	}

	if err != nil {
		return false, fmt.Errorf("encode album art: %w", err)
	}

	// Paletted or heavily compressed art can grow as 8-bit truecolor.
	if out.Len() >= len(data) {
		return false, nil
	}

	if err = writeFileAtomic(path, out.Bytes()); err != nil {
		return false, fmt.Errorf("write album art: %w", err)
	}

	return true, nil
}

// thumbnailDataURL shrinks a data URL's image to artThumbSize as a JPEG. Art that's already small, or in
// a format the standard library can't decode (WebP), is returned unchanged; art over maxArtPixels is
// dropped, since the webview would decode it too.
func thumbnailDataURL(art string) string {
	_, encoded, ok := strings.Cut(art, ";base64,")
	if !ok {
		return art
	}

	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return art
	}

	if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && config.Width*config.Height > maxArtPixels {
		return ""
	}

	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || max(img.Bounds().Dx(), img.Bounds().Dy()) <= artThumbSize {
		return art
	}

	var out bytes.Buffer
	if err = jpeg.Encode(&out, downscale(img, artThumbSize), &jpeg.Options{Quality: artThumbQuality}); err != nil {
		return art
	}

	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}
