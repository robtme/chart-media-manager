package logic

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	cache "github.com/Code-Hex/go-generics-cache"
	"github.com/robtme/chart-media-manager/pkg/chorus"
	"github.com/robtme/chart-media-manager/pkg/deezer"
	"github.com/robtme/chart-media-manager/pkg/lastfm"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/robtme/chart-media-manager/pkg/rhythmverse"
	"github.com/robtme/chart-media-manager/pkg/spotify"
	"github.com/robtme/chart-media-manager/pkg/youtube"
)

const (
	// chorusConcurrentPages bounds the Chorus pages auto-pagination fetches at once.
	chorusConcurrentPages = 3
	// chorusPageSize is how many results Chorus returns per page.
	chorusPageSize = 10
	// gameFormatCloneHero is the download format of a chart Clone Hero loads as is.
	gameFormatCloneHero = "ch"
	// librarySampleSize is how many artists LibraryArtists picks, about what a Last.fm library returns.
	librarySampleSize = 60
	// rhythmVersePageSize is the RhythmVerse page size when auto-pagination is off.
	rhythmVersePageSize = 25
	// searchCacheTTL is how long a source's response to a search is reused, so repeating a search or
	// paging back doesn't refetch it. Neither source sends cache headers, and both search over POST.
	searchCacheTTL = 10 * time.Minute
	// searchCacheSize bounds the cached responses; a RhythmVerse page can run to hundreds of KB.
	searchCacheSize = 200
	// searchSourcesTimeout caps how long a search waits on the chart sources altogether.
	searchSourcesTimeout = 10 * time.Second
	// searchTimeout bounds one lookup of a search lead, preview or album; the bodies are small.
	searchTimeout = 30 * time.Second
)

// difficultyNames normalizes the difficulty spellings sources use (RhythmVerse short codes, Chorus
// lowercase names) to the names charts use.
var difficultyNames = map[string]string{
	"e": difficultyEasy, "easy": difficultyEasy,
	"m": difficultyMedium, "medium": difficultyMedium,
	"h": difficultyHard, "hard": difficultyHard,
	"x": difficultyExpert, "expert": difficultyExpert,
}

// sourceSearch is one source's raw results, before deduplication and duplicate flagging. Pages is how
// many results pages the source's matches span.
type sourceSearch struct {
	pages   int
	results []model.SearchResult
}

// LastFMLibraryArtists samples the artists in a Last.fm user's library, as leads to search for charts.
func (s *Service) LastFMLibraryArtists(ctx context.Context, user string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	artists, err := lastfm.LibraryArtists(ctx, s.httpClient, user)
	if err != nil {
		return nil, fmt.Errorf("fetch last.fm library: %w", err)
	}

	return model.UniqueArtists(artists), nil
}

// LibraryArtists picks a random mix of the artists in any library (local, remote, or a server's through
// its mirror row), as leads to search for more of their charts. Each call picks afresh.
func (s *Service) LibraryArtists(ctx context.Context, libraryID string) ([]string, error) {
	songs, err := s.FindSongsByLibraryID(ctx, libraryID, &model.SongFilter{Archived: new(false)})
	if err != nil {
		return nil, fmt.Errorf("find library songs: %w", err)
	}

	artists := make([]string, len(songs))
	for i, song := range songs {
		artists[i] = song.Artist
	}

	unique := model.UniqueArtists(artists)
	rand.Shuffle(len(unique), func(i int, j int) { unique[i], unique[j] = unique[j], unique[i] }) //nolint:gosec // Suggesting artists isn't security-sensitive.

	// Re-sorted, alphabetically like the other artist sources.
	return model.UniqueArtists(unique[:min(len(unique), librarySampleSize)]), nil
}

// Search searches the requested chart sources together (every source by default). A source that fails
// is named in the response's Unavailable rather than failing the search, unless every one failed.
func (s *Service) Search(ctx context.Context, scope model.SearchScope, request model.SearchRequest) (*model.SearchResponse, error) {
	results, pages, unavailable := s.searchSources(ctx, s.settings.Load(), scope.Page, request)

	requested := 0
	for _, source := range []model.Source{model.SourceChorus, model.SourceRhythmVerse} {
		if request.Searches(source) {
			requested++
		}
	}

	if requested > 0 && len(unavailable) == requested {
		// Every source fails when the search was cancelled (superseded, or the page left); say that instead.
		if err := ctx.Err(); err != nil {
			return nil, err //nolint:wrapcheck // The UI matches context.Canceled.
		}

		return nil, fmt.Errorf("%w (%s)", errSourcesUnavailable, strings.Join(unavailable, ", "))
	}

	response := s.finalizeSearchResponse(ctx, scope, results)
	response.Results = groupResults(s.settings.Load(), response.Results)
	response.Found = len(response.Results)
	response.Pages = pages
	response.Unavailable = unavailable

	return response, nil
}

// SearchDeezerPreviews searches Deezer for song previews, the UI's fallback when iTunes lacks the original.
func (s *Service) SearchDeezerPreviews(ctx context.Context, term string) ([]deezer.Track, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	return deezer.Search(ctx, s.httpClient, term) //nolint:wrapcheck // deezer.Search already says what failed.
}

// SearchRhythmVerseAlbums searches for albums on RhythmVerse.
func (s *Service) SearchRhythmVerseAlbums(ctx context.Context, text string) (*rhythmverse.AlbumResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	albums, err := searchCached(s, "rhythmverse-albums|"+text, func() (*rhythmverse.AlbumResponse, error) {
		return rhythmverse.SearchAlbums(ctx, s.httpClient, text, rhythmVersePageSize)
	})
	if err != nil {
		return nil, fmt.Errorf("search rhythmverse albums: %w", err)
	}

	return albums, nil
}

// SpotifyPlaylistArtists returns the artists of a public Spotify playlist, as leads to search for charts.
func (s *Service) SpotifyPlaylistArtists(ctx context.Context, link string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	artists, err := spotify.PlaylistArtists(ctx, s.httpClient, link)
	if err != nil {
		return nil, fmt.Errorf("fetch spotify playlist: %w", err)
	}

	return model.UniqueArtists(artists), nil
}

// YouTubePlaylistArtists returns the artists of a public YouTube playlist, as leads to search for charts.
func (s *Service) YouTubePlaylistArtists(ctx context.Context, link string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()

	artists, err := youtube.PlaylistArtists(ctx, s.httpClient, link)
	if err != nil {
		return nil, fmt.Errorf("fetch youtube playlist: %w", err)
	}

	return model.UniqueArtists(artists), nil
}

// autoPaginateChorus fetches the Chorus pages after the first, up to the auto-paginate threshold or the
// last page found holds. They're fetched concurrently (one request per page would otherwise outlast
// searchSourcesTimeout) and joined in order, stopping at the first that failed or came back short.
func (s *Service) autoPaginateChorus(ctx context.Context, request chorus.SearchRequest, settings *model.Settings, initialData []*chorus.Song, found int) []*chorus.Song {
	// Clipped so appending never writes into the spare capacity of a cached page another search shares.
	allSongs := slices.Clip(initialData)

	// A short first page is already the last one.
	if settings.AutoPaginateThreshold <= 0 || len(initialData) < chorusPageSize {
		return allSongs
	}

	lastPage := pageCount(found, chorusPageSize)
	extra := min(chorusPagesPerPage(settings), lastPage-request.Page+1) - 1
	pages := make([][]*chorus.Song, max(extra, 0))
	errs := make([]error, len(pages))
	limit := make(chan struct{}, chorusConcurrentPages)

	var wg sync.WaitGroup

	for i := range pages {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()

			pageRequest := request
			pageRequest.Page += i + 1

			next, err := s.searchChorusPage(ctx, pageRequest)
			if err != nil {
				errs[i] = err

				return
			}

			pages[i] = next.Data
		})
	}

	wg.Wait()

	for i, page := range pages {
		if errs[i] != nil {
			if ctx.Err() == nil {
				s.logger.Warn().Err(errs[i]).Int("page", request.Page+i+1).Msg("Failed to fetch chorus page; returning results so far")
			}

			break
		}

		allSongs = append(allSongs, page...)

		if len(page) < chorusPageSize {
			break
		}
	}

	return allSongs
}

// boolFirst orders the true side of a differing pair first.
func boolFirst(aIsTrue bool) int {
	if aIsTrue {
		return -1
	}

	return 1
}

// charterRank scores a charter from the charter rankings: an exact name match, otherwise the best-ranked
// ranking name the charter contains (so "Harmonix Official" ranks as "harmonix"). Icon codes aren't
// matched here: a substring of a charter's name isn't an icon.
func charterRank(settings *model.Settings, charter string) int {
	charter = strings.ToLower(charter)

	if score := settings.CharterRankings[charter]; score > 0 {
		return score
	}

	top := 0

	for name, rank := range settings.CharterRankings {
		if name != "" && strings.Contains(charter, strings.ToLower(name)) {
			top = max(top, rank)
		}
	}

	return top
}

// checkRequirements reports whether a search result's instruments satisfy every requirement, whether
// that's unknowable (the source listed no instruments), and what's missing.
func checkRequirements(settings *model.Settings, instruments map[string][]string) (bool, bool, string) {
	if len(settings.MinRequirements) == 0 {
		return true, false, ""
	}

	if len(instruments) == 0 {
		return false, true, "Unknown (no instrument data)"
	}

	var missing []string

	for _, req := range unmetRequirements(instruments, settings.MinRequirements) {
		missing = append(missing, fmt.Sprintf("%s (%s)", prettyInstrumentName(req.Instrument), req.MinDifficulty))
	}

	if len(missing) > 0 {
		return false, false, "Missing requirements: " + strings.Join(missing, ", ")
	}

	return true, false, ""
}

// chorusIdenticalNotes finds the difficulties of a Chorus chart that share notes, by the rule a scan
// applies to a downloaded chart.
func chorusIdenticalNotes(song *chorus.Song) map[string][]string {
	sequences := make(map[string]map[string]string)

	for _, track := range song.NotesData.TrackHashes {
		inst := cmp.Or(model.SourceInstrumentName(track.Instrument), track.Instrument)
		if sequences[inst] == nil {
			sequences[inst] = make(map[string]string)
		}

		sequences[inst][cmp.Or(difficultyNames[strings.ToLower(track.Difficulty)], track.Difficulty)] = track.Hash
	}

	return findIdenticalNotes(sequences)
}

// chorusPagesPerPage is how many Chorus pages make up one page of results: enough to reach the
// auto-paginate threshold, or one when it's off.
func chorusPagesPerPage(settings *model.Settings) int {
	if settings.AutoPaginateThreshold <= 0 {
		return 1
	}

	return pageCount(settings.AutoPaginateThreshold, chorusPageSize)
}

// chorusRequest maps a search onto Chorus's request: the advanced fields match exactly; otherwise the
// query is free text.
func chorusRequest(request model.SearchRequest, page int) chorus.SearchRequest {
	chorusReq := chorus.SearchRequest{Page: page, Source: "website"}

	if request.Artist != "" || request.Album != "" || request.Charter != "" {
		chorusReq.Album = chorus.SearchValue{Value: request.Album, Exact: request.Album != ""}
		chorusReq.Artist = chorus.SearchValue{Value: request.Artist, Exact: request.Artist != ""}
		chorusReq.Charter = chorus.SearchValue{Value: request.Charter, Exact: request.Charter != ""}
	} else {
		chorusReq.Search = request.Query
	}

	return chorusReq
}

// chorusResults maps Chorus songs to search results, judged against the requirements and the identical-notes rule.
func chorusResults(settings *model.Settings, songs []*chorus.Song) []model.SearchResult {
	results := make([]model.SearchResult, 0, len(songs))

	for _, song := range songs {
		result := model.SearchResult{
			Listings: []model.Listing{{
				Source:         model.SourceChorus,
				SourceID:       strconv.Itoa(song.ChartID),
				MD5:            song.MD5,
				DownloadFormat: gameFormatCloneHero,
				DownloadURL:    chorus.MirrorURL(song.MD5),
				HostURL:        song.DriveURL(),
			}},
			Artist:         song.Artist,
			Title:          song.Name,
			Album:          song.Album,
			Charter:        song.Charter,
			Icon:           song.Icon,
			AlbumArtURL:    song.AlbumArtURL(),
			SongLength:     int((time.Duration(song.SongLength) * time.Millisecond) / time.Second),
			DirectDownload: true,
			Instruments:    make(map[string][]string),
			SourcePriority: scoreSong(settings, &model.Song{Charter: song.Charter, Icon: song.Icon}),
		}

		if t, err := time.Parse(time.RFC3339, song.ModifiedTime); err == nil {
			result.SortValue = t.Unix()
		} else {
			result.SortValue = int64(song.ChartID)
		}

		for _, nc := range song.NotesData.NoteCounts {
			inst := cmp.Or(model.SourceInstrumentName(nc.Instrument), nc.Instrument)
			diff := cmp.Or(difficultyNames[strings.ToLower(nc.Difficulty)], nc.Difficulty)
			result.Instruments[inst] = append(result.Instruments[inst], diff)
		}

		// Chorus hashes each difficulty's notes, so the identical-notes check cleanup runs after a
		// download can block the chart before it's downloaded at all.
		if identical := judgedIdenticalNotes(settings, chorusIdenticalNotes(song)); len(identical) > 0 {
			result.Blocked = identicalNotesReason(identical)
		}

		result.MatchesRequirements, result.IsUnknown, result.Reason = checkRequirements(settings, result.Instruments)
		results = append(results, result)
	}

	return results
}

// compareResults orders two charts of a song best first by the rule cleanup keeps duplicates by
// (isBetter), with a blocked chart last since cleanup would archive it, and the more downloaded winning ties.
func compareResults(settings *model.Settings, a *model.SearchResult, b *model.SearchResult) int {
	if (a.Blocked == "") != (b.Blocked == "") {
		return boolFirst(a.Blocked == "")
	}

	songA := &model.Song{Artist: a.Artist, Charter: a.Charter, Icon: a.Icon, Instruments: a.Instruments}
	songB := &model.Song{Artist: b.Artist, Charter: b.Charter, Icon: b.Icon, Instruments: b.Instruments}

	switch {
	case isBetter(settings, songA, false, songB, false):
		return -1
	case isBetter(settings, songB, false, songA, false):
		return 1
	}

	return cmp.Compare(b.Downloads, a.Downloads)
}

// deduplicateResults keeps one result per song, in first-seen order: Chorus over RhythmVerse (a
// direct .sng), otherwise the newer upload. The other copies' listings follow the winner's, for a download
// to fall back on, and their downloads add to its count.
func deduplicateResults(results []model.SearchResult) []model.SearchResult {
	index := make(map[string]int, len(results))
	deduped := make([]model.SearchResult, 0, len(results))

	for _, res := range results {
		key := model.SongKey(res.Artist, res.Title, res.Charter)

		// A title that normalizes to nothing ("?", "!!!") would match every such chart by the charter.
		i, seen := index[key]
		if !seen || model.NormalizeMetadata(res.Title) == "" {
			index[key] = len(deduped)
			deduped = append(deduped, res)

			continue
		}

		existing := deduped[i]
		resChorus := res.Listings[0].Source == model.SourceChorus
		existingChorus := existing.Listings[0].Source == model.SourceChorus

		winner, loser := existing, res
		if (resChorus && !existingChorus) || (resChorus == existingChorus && res.SortValue > existing.SortValue) {
			winner, loser = res, existing
		}

		winner.Listings = append(slices.Clip(winner.Listings), loser.Listings...)
		winner.Downloads += loser.Downloads
		deduped[i] = winner
	}

	return deduped
}

// finalizeSearchResponse dedupes results, flags blocklisted ones and ones already in the scope's library,
// and orders them: matching first, then unknown, then by source priority and title.
func (s *Service) finalizeSearchResponse(ctx context.Context, scope model.SearchScope, results []model.SearchResult) *model.SearchResponse {
	results = deduplicateResults(results)
	s.markBlocked(ctx, results)

	if scope.LibraryID != "" {
		catalogCtx, cancel := context.WithTimeout(ctx, catalogTimeout)
		defer cancel()

		if songs, err := s.FindSongsByLibraryID(catalogCtx, scope.LibraryID, &model.SongFilter{Archived: new(false)}); err != nil {
			// A cancelled search's response is dropped, so its missing duplicate flags don't matter.
			if ctx.Err() == nil {
				s.logger.Warn().Err(err).Str("libraryID", scope.LibraryID).Msg("Failed to load destination songs; duplicates won't be flagged")
			}
		} else {
			exact := make(map[string]bool, len(songs))
			partial := make(map[string]bool, len(songs))

			for _, song := range songs {
				exact[model.SongKey(song.Artist, song.Name, song.Charter)] = true
				partial[model.SongKey(song.Artist, song.Name, "")] = true
			}

			for i, res := range results {
				switch {
				case exact[model.SongKey(res.Artist, res.Title, res.Charter)]:
					results[i].Duplicate = model.DuplicateExact
				case partial[model.SongKey(res.Artist, res.Title, "")]:
					results[i].Duplicate = model.DuplicatePartial
				}
			}
		}
	}

	slices.SortStableFunc(results, func(a model.SearchResult, b model.SearchResult) int {
		if a.MatchesRequirements != b.MatchesRequirements {
			return boolFirst(a.MatchesRequirements)
		}

		if a.IsUnknown != b.IsUnknown {
			return boolFirst(a.IsUnknown)
		}

		// Case-insensitive, or every capitalised title sorts ahead of every lowercase one.
		return cmp.Or(
			cmp.Compare(b.SourcePriority, a.SourcePriority),
			strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)),
			strings.Compare(strings.ToLower(a.Artist), strings.ToLower(b.Artist)),
			strings.Compare(strings.ToLower(a.Charter), strings.ToLower(b.Charter)),
		)
	})

	return &model.SearchResponse{Results: results, Found: len(results)}
}

// groupResults folds each song's charts into its best (compareResults), with the rest as its Others. A
// song keeps the place of its first chart.
func groupResults(settings *model.Settings, results []model.SearchResult) []model.SearchResult {
	index := make(map[string]int, len(results))

	var groups [][]model.SearchResult

	for _, res := range results {
		key := model.SongKey(res.Artist, res.Title, "")

		// A title that normalizes to nothing ("?", "!!!") would match every such song by the artist.
		i, seen := index[key]
		if !seen || model.NormalizeMetadata(res.Title) == "" {
			i = len(groups)
			index[key] = i
			groups = append(groups, nil)
		}

		groups[i] = append(groups[i], res)
	}

	grouped := make([]model.SearchResult, len(groups))

	for i, group := range groups {
		slices.SortStableFunc(group, func(a model.SearchResult, b model.SearchResult) int {
			return compareResults(settings, &a, &b)
		})

		grouped[i] = group[0]
		if len(group) > 1 {
			grouped[i].Others = group[1:]
		}
	}

	return grouped
}

// pageCount is how many pages total results span at perPage a page.
func pageCount(total int, perPage int) int {
	return (total + perPage - 1) / perPage
}

// rhythmVerseDifficulties lists the difficulties RhythmVerse marks present. It sends a map of short
// codes (e, m, h, x) to 1/true, or an empty array when an instrument has none.
func rhythmVerseDifficulties(data any) []string {
	codes, ok := data.(map[string]any)
	if !ok {
		return nil
	}

	var present []string

	for _, code := range []string{"e", "m", "h", "x"} {
		switch v := codes[code].(type) {
		case bool:
			if v {
				present = append(present, difficultyNames[code])
			}
		case float64:
			if v != 0 {
				present = append(present, difficultyNames[code])
			}
		case string:
			if v == "1" || strings.EqualFold(v, "true") {
				present = append(present, difficultyNames[code])
			}
		}
	}

	return present
}

// rhythmVerseResults maps a RhythmVerse response to search results, judged against the requirements.
func rhythmVerseResults(settings *model.Settings, res *rhythmverse.SearchResponse) []model.SearchResult {
	results := make([]model.SearchResult, 0, len(res.Data.Songs))

	for _, song := range res.Data.Songs {
		result := model.SearchResult{
			Listings: []model.Listing{{
				Source:         model.SourceRhythmVerse,
				SourceID:       strconv.Itoa(song.Data.SongID),
				DownloadFormat: song.File.GameFormat,
				DownloadURL:    song.File.DownloadURL,
				HostURL:        song.File.HostURL(),
			}},
			Artist:         song.Data.Artist,
			Title:          song.Data.Title,
			Album:          song.Data.Album,
			AlbumArtURL:    song.Data.AlbumArtURL(),
			Charter:        song.File.Author.Name,
			SongLength:     song.Data.SongLength,
			DirectDownload: true,
			Downloads:      song.File.Downloads,
			Instruments:    make(map[string][]string),
			SourcePriority: charterRank(settings, song.File.Author.Name),
			SortValue:      int64(song.Data.SongID),
		}

		// record_updated is unix seconds; update_date is a local time with no zone, so it's not used.
		if song.Data.RecordUpdated > 0 {
			result.SortValue = song.Data.RecordUpdated
		}

		for name, difficulties := range song.File.Difficulties {
			if diffs := rhythmVerseDifficulties(difficulties); len(diffs) > 0 {
				result.Instruments[strings.ToLower(name)] = diffs
			}
		}

		result.MatchesRequirements, result.IsUnknown, result.Reason = checkRequirements(settings, result.Instruments)
		results = append(results, result)
	}

	return results
}

// searchCached returns fetch's response, reused under key for searchCacheTTL. Failures aren't cached, so
// a source that was down is asked again next time. Cached responses are shared, so callers mustn't
// modify them.
func searchCached[T any](s *Service, key string, load func() (T, error)) (T, error) {
	if cached, ok := s.searchCache.Get(key); ok {
		if value, isT := cached.(T); isT {
			return value, nil
		}
	}

	value, err := load()
	if err != nil {
		return value, err
	}

	s.searchCache.Set(key, value, cache.WithExpiration(searchCacheTTL))

	return value, nil
}

// searchChorus searches Chorus for one page of results, auto-paginating when the settings ask for it.
func (s *Service) searchChorus(ctx context.Context, settings *model.Settings, request chorus.SearchRequest) (*sourceSearch, error) {
	if len(settings.MinRequirements) > 0 {
		request.Difficulty = strings.ToLower(settings.MinRequirements[0].MinDifficulty)
		request.Instrument = model.SourceInstrumentName(settings.MinRequirements[0].Instrument)
	}

	res, err := s.searchChorusPage(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("search chorus: %w", err)
	}

	songs := s.autoPaginateChorus(ctx, request, settings, res.Data, res.Found)

	return &sourceSearch{results: chorusResults(settings, songs), pages: pageCount(res.Found, chorusPagesPerPage(settings)*chorusPageSize)}, nil
}

// searchChorusPage fetches one page of a Chorus search, reused from the search cache when it's fresh.
func (s *Service) searchChorusPage(ctx context.Context, request chorus.SearchRequest) (*chorus.SearchResponse, error) {
	return searchCached(s, fmt.Sprintf("chorus|%+v", request), func() (*chorus.SearchResponse, error) {
		return chorus.Search(ctx, s.httpClient, request)
	})
}

// searchRhythmVerse searches RhythmVerse for one page of results, reusing a fresh cached response.
func (s *Service) searchRhythmVerse(ctx context.Context, settings *model.Settings, request rhythmverse.SearchRequest) (*sourceSearch, error) {
	request.Records = rhythmVersePageSize
	if settings.AutoPaginateThreshold > 0 {
		request.Records = settings.AutoPaginateThreshold
	}

	// RhythmVerse names instruments like Chorus does (guitar, not the chart's "Single").
	if len(settings.MinRequirements) > 0 {
		request.Instrument = model.SourceInstrumentName(settings.MinRequirements[0].Instrument)
	}

	res, err := searchCached(s, fmt.Sprintf("rhythmverse|%+v", request), func() (*rhythmverse.SearchResponse, error) {
		return rhythmverse.Search(ctx, s.httpClient, request)
	})
	if err != nil {
		return nil, fmt.Errorf("search rhythmverse: %w", err)
	}

	return &sourceSearch{results: rhythmVerseResults(settings, res), pages: pageCount(res.Data.Records.TotalFiltered, request.Records)}, nil
}

// searchRhythmVerseFields searches RhythmVerse by one of the request's fields: it combines them
// unreliably, so the rest filter its results.
func (s *Service) searchRhythmVerseFields(ctx context.Context, settings *model.Settings, page int, request model.SearchRequest) (*sourceSearch, error) {
	rvRequest := rhythmverse.SearchRequest{Page: page}
	name := request.Query

	switch {
	case request.AlbumSlug != "" || request.Album != "":
		rvRequest.Album = cmp.Or(request.AlbumSlug, request.Album)
	case request.Artist != "":
		rvRequest.Artist = request.Artist
	case request.Charter != "":
		rvRequest.Author = request.Charter
	default:
		rvRequest.Text, name = request.Query, ""
	}

	raw, err := s.searchRhythmVerse(ctx, settings, rvRequest)
	if err != nil {
		return nil, err
	}

	// Compared normalized, as duplicates are, so "blink 182" finds "blink-182".
	contains := func(have string, want string) bool {
		want = model.NormalizeMetadata(want)

		return want == "" || strings.Contains(model.NormalizeMetadata(have), want)
	}

	raw.results = slices.DeleteFunc(raw.results, func(result model.SearchResult) bool {
		return !contains(result.Artist, request.Artist) || !contains(result.Album, request.Album) ||
			!contains(result.Charter, request.Charter) || !contains(result.Title, name)
	})

	return raw, nil
}

// searchSources fetches one page from each requested source, returning the combined raw results and how
// many pages there are, which runs until the longest source is exhausted. A source that fails is
// logged, left out, and named in the returned unavailable list.
func (s *Service) searchSources(ctx context.Context, settings *model.Settings, page int, request model.SearchRequest) ([]model.SearchResult, int, []string) {
	// One deadline covers every source, so a slow source or a long Chorus auto-pagination (one request
	// per page) can't leave the search spinning; Chorus keeps the pages it fetched in time.
	searchCtx, cancel := context.WithTimeout(ctx, searchSourcesTimeout)
	defer cancel()

	chorusPage, rvPage := sourcePages(settings, page)
	searches := make(map[model.Source]func() (*sourceSearch, error))

	if request.Searches(model.SourceChorus) {
		searches[model.SourceChorus] = func() (*sourceSearch, error) {
			return s.searchChorus(searchCtx, settings, chorusRequest(request, chorusPage))
		}
	}

	if request.Searches(model.SourceRhythmVerse) {
		searches[model.SourceRhythmVerse] = func() (*sourceSearch, error) {
			return s.searchRhythmVerseFields(searchCtx, settings, rvPage, request)
		}
	}

	// The sources are independent, so they're fetched together rather than one after the other.
	var mu sync.Mutex
	var wg sync.WaitGroup

	pages := 0

	var results []model.SearchResult

	var unavailable []string

	for source, search := range searches {
		wg.Go(func() {
			raw, err := search()

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				// A cancelled search (superseded, or the page left) isn't a failure worth logging; its
				// response is dropped. A source that ran out of time is, as a warning: slow sources happen.
				switch {
				case ctx.Err() != nil:
				case errors.Is(err, context.DeadlineExceeded):
					s.logger.Warn().Err(err).Str("source", string(source)).Msg("Search timed out")
				default:
					s.logger.Error().Err(err).Str("source", string(source)).Msg("Search failed")
				}

				unavailable = append(unavailable, string(source))

				return
			}

			results = append(results, raw.results...)
			pages = max(pages, raw.pages)
		})
	}

	wg.Wait()
	slices.Sort(unavailable)

	return results, pages, unavailable
}

// sourcePages maps a page of results (from 1) onto the Chorus and RhythmVerse pages to fetch. A results
// page spans chorusPagesPerPage Chorus pages, while RhythmVerse pages are sized to the whole results page.
func sourcePages(settings *model.Settings, page int) (int, int) {
	page = max(page, 1)

	return (page-1)*chorusPagesPerPage(settings) + 1, page
}
