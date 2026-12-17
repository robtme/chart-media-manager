package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/robtme/chart-media-manager/pkg/chorus"
	"github.com/robtme/chart-media-manager/pkg/httpclient"
	"github.com/robtme/chart-media-manager/pkg/model"
)

const (
	// maxManifestSize caps a manifest read from a file or link; a 10,000-song library's is a few MB.
	maxManifestSize = 32 << 20
	// maxRedirects matches net/http's default limit.
	maxRedirects = 10
)

// manifestHTTP fetches manifests hosted as plain files, shared so connections are reused. Every
// redirect is held to the same public https rule as the link itself.
var manifestHTTP = publicHTTPSClient(errManifestURL)

// ExportLibraryManifest writes a library's active songs as a manifest file, the catalog its share
// serves, so it can be shared without one: anyone can import it or host it as a remote library's link.
func (s *Service) ExportLibraryManifest(ctx context.Context, libraryID string, path string) error {
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return err
	}

	if !library.Capabilities.Share {
		return model.ErrLibraryUnsupported
	}

	songs, err := s.FindSongsByLibraryID(ctx, libraryID, &model.SongFilter{Archived: new(false)})
	if err != nil {
		return err
	}

	// Folders on this machine are no one else's business, as the share hides them too.
	model.HideSongPaths(songs...)

	data, err := json.Marshal(model.LibraryManifest{Songs: songs})
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}

	if err = os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

// ImportLibraryManifest queues a manifest file's songs for download into a library from their origins,
// skipping those it has or has queued, blocklisted ones, those failing requirements, and those only the
// manifest's owner has.
func (s *Service) ImportLibraryManifest(ctx context.Context, libraryID string, path string) (*model.ManifestImportResult, error) {
	library, err := s.FindLibraryByID(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	if !library.Capabilities.AddSongs {
		return nil, model.ErrLibraryUnsupported
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	manifest, err := readManifest(file)
	if err != nil {
		return nil, err
	}

	present, err := s.librarySongKeys(ctx, libraryID)
	if err != nil {
		return nil, err
	}

	var counts model.ManifestImportResult

	settings := s.settings.Load()
	seen := make(map[string]bool, len(manifest.Songs))
	candidates := make([]model.SearchResult, 0, len(manifest.Songs))

	for _, song := range manifest.Songs {
		key := model.SongKey(song.Artist, song.Name, song.Charter)
		if seen[key] {
			continue
		}

		seen[key] = true
		result, ok := originResult(song)

		switch {
		case present[key]:
			counts.Present++
		case !ok:
			counts.NoOrigin++
		default:
			if met, _ := meetsRequirements(&model.Song{Instruments: originInstruments(song, settings.GenerateDifficulties)}, settings.MinRequirements); !met {
				counts.Unmet++

				continue
			}

			candidates = append(candidates, result)
		}
	}

	s.markBlocked(ctx, candidates)

	queued := slices.DeleteFunc(candidates, func(result model.SearchResult) bool { return result.Blocked != "" })
	counts.Blocked = len(candidates) - len(queued)
	counts.Queued = len(queued)

	s.DownloadSongs(libraryID, queued)

	return &counts, nil
}

// getManifest fetches a manifest hosted as a plain file, or nil when it's unchanged since etag.
func getManifest(ctx context.Context, link string, etag string) (*model.LibraryManifest, string, error) {
	if !isPublicHTTPS(link) {
		return nil, "", errManifestURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", httpclient.UserAgent)

	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	res, err := manifestHTTP.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("fetch manifest: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotModified {
		return nil, etag, nil
	}

	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("fetch manifest: unexpected status: %s", res.Status)
	}

	manifest, err := readManifest(res.Body)
	if err != nil {
		return nil, "", err
	}

	return manifest, res.Header.Get("ETag"), nil
}

// isManifestURL reports whether a remote library's link is a manifest hosted as a plain file rather
// than a CMM share. Share links always carry a token and never a .json path; a signed file link can
// carry a token of its own.
func isManifestURL(link string) bool {
	u, err := url.Parse(link)

	return err == nil && (!u.Query().Has("token") || strings.HasSuffix(strings.ToLower(u.Path), ".json"))
}

// librarySongKeys returns the model.SongKey of every song a library has, active or archived, or has on
// the download queue.
func (s *Service) librarySongKeys(ctx context.Context, libraryID string) (map[string]bool, error) {
	keys := make(map[string]bool)

	for _, archived := range []bool{false, true} {
		songs, err := s.FindSongsByLibraryID(ctx, libraryID, &model.SongFilter{Archived: &archived})
		if err != nil {
			return nil, err
		}

		for _, song := range songs {
			keys[model.SongKey(song.Artist, song.Name, song.Charter)] = true
		}
	}

	for _, job := range s.FindDownloadQueue() {
		if job.LibraryID == libraryID && !job.Finished() {
			keys[model.SongKey(job.Result.Artist, job.Result.Title, job.Result.Charter)] = true
		}
	}

	return keys, nil
}

// originInstruments returns what a manifest song's origin download charts: the owner's generated
// difficulties only come back when this client generates them too.
func originInstruments(song *model.Song, generates bool) map[string][]string {
	if generates || len(song.Generated) == 0 {
		return song.Instruments
	}

	instruments := make(map[string][]string, len(song.Instruments))

	for inst, diffs := range song.Instruments {
		for _, diff := range diffs {
			if !slices.Contains(song.Generated, diff+inst) {
				instruments[inst] = append(instruments[inst], diff)
			}
		}
	}

	return instruments
}

// originResult maps a manifest song's origin to a download the queue runs: Chorus's mirror when it
// holds the chart, else the charter's link. ok is false when the song has neither.
func originResult(song *model.Song) (model.SearchResult, bool) {
	result := model.SearchResult{
		Album:       song.Album,
		Artist:      song.Artist,
		Charter:     song.Charter,
		Instruments: song.Instruments,
		Title:       song.Name,
	}
	listing := model.Listing{MD5: song.DownloadHash, HostURL: originURL(song)}

	switch {
	case hasMirror(song):
		listing.Source, listing.DownloadURL = model.SourceChorus, chorus.MirrorURL(song.DownloadHash)
	case listing.HostURL != "":
		listing.Source, listing.DownloadURL = model.SourceRhythmVerse, listing.HostURL
	default:
		return result, false
	}

	result.Listings = []model.Listing{listing}

	return result, true
}

// publicHTTPSClient returns a client that follows a redirect only to a public https link, failing with
// rejected otherwise, so a link someone else wrote can't bounce this client onto localhost or its LAN.
func publicHTTPSClient(rejected error) *http.Client {
	httpClient := httpclient.New()
	httpClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects || !isPublicHTTPS(req.URL.String()) {
			return rejected
		}

		return nil
	}

	return httpClient
}

// readManifest decodes a manifest, refusing one over maxManifestSize.
func readManifest(r io.Reader) (*model.LibraryManifest, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxManifestSize+1))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}

	if len(data) > maxManifestSize {
		return nil, errManifestTooLarge
	}

	var manifest model.LibraryManifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}

	// Anyone can write a manifest, and a null entry would crash whatever reads the song.
	manifest.Songs = slices.DeleteFunc(manifest.Songs, func(song *model.Song) bool { return song == nil })

	return &manifest, nil
}
