package logic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	cache "github.com/Code-Hex/go-generics-cache"
	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/chorus"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// The rank mustn't depend on which matching key a map iteration hits first.
func TestCharterRank(t *testing.T) {
	settings := &model.Settings{CharterRankings: map[string]int{"harm": 1, "harmonix": 5}}

	tests := []struct {
		charter string
		name    string
		want    int
	}{
		{name: "best of several matching keys", charter: "Harmonix Official", want: 5},
		{name: "exact match", charter: "harmonix", want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 50 {
				if got := charterRank(settings, tt.charter); got != tt.want {
					t.Fatalf("charterRank(%q) = %d, want %d", tt.charter, got, tt.want)
				}
			}
		})
	}

	t.Run("icon code inside a charter name does not rank", func(t *testing.T) {
		settings := &model.Settings{IconRankings: map[string]int{"bh": 3}, CharterRankings: map[string]int{"harmonix": 5}}

		if got := charterRank(settings, "Abhinav"); got != 0 {
			t.Fatalf("charterRank(Abhinav) = %d, want 0", got)
		}
	})
}

func TestCheckRequirements(t *testing.T) {
	settings := &model.Settings{MinRequirements: []model.InstrumentRequirement{{Instrument: "Single", MinDifficulty: "Expert"}}}

	tests := []struct {
		instruments map[string][]string
		name        string
		wantReason  string
		wantOK      bool
		wantUnknown bool
	}{
		{name: "source naming", instruments: map[string][]string{"guitar": {"Expert"}}, wantOK: true},
		{name: "chart naming", instruments: map[string][]string{"Single": {"Expert"}}, wantOK: true},
		{name: "lower case", instruments: map[string][]string{"single": {"expert"}}, wantOK: true},
		{name: "no instrument data", instruments: map[string][]string{}, wantUnknown: true, wantReason: "Unknown (no instrument data)"},
		{name: "missing instrument", instruments: map[string][]string{"bass": {"Expert"}}, wantReason: "Missing requirements: Guitar (Expert)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, unknown, reason := checkRequirements(settings, tt.instruments)
			if ok != tt.wantOK || unknown != tt.wantUnknown || reason != tt.wantReason {
				t.Errorf("checkRequirements(%v) = %v, %v, %q, want %v, %v, %q", tt.instruments, ok, unknown, reason, tt.wantOK, tt.wantUnknown, tt.wantReason)
			}
		})
	}
}

func TestChorusResults(t *testing.T) {
	settings := &model.Settings{CharterRankings: map[string]int{"harmonix": 5}}

	results := chorusResults(settings, []*chorus.Song{{Charter: "Harmonix", Name: "Song", Artist: "Band"}})
	if len(results) != 1 || results[0].SourcePriority != 5 {
		t.Fatalf("chorus result priority = %+v, want 5", results)
	}

	// Chorus results are blocked by the same identical-notes rule a scan applies after download.
	t.Run("identical notes", func(t *testing.T) {
		song := func(hashes ...string) *chorus.Song {
			s := &chorus.Song{Artist: "A", Name: "B", Charter: "C"}
			for i, hash := range hashes {
				s.NotesData.TrackHashes = append(s.NotesData.TrackHashes, chorus.TrackHash{
					Instrument: "guitar", Difficulty: []string{"expert", "hard", "medium", "easy"}[i], Hash: hash,
				})
			}

			return s
		}

		tests := []struct {
			blocked bool
			ignored []string
			name    string
			song    *chorus.Song
		}{
			{name: "three identical difficulties", song: song("x", "x", "x", "y"), blocked: true},
			{name: "two identical difficulties are normal", song: song("x", "x", "y", "z")},
			{name: "ignored instrument", song: song("x", "x", "x", "x"), ignored: []string{"Single"}},
			{name: "no hashes", song: song()},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				results := chorusResults(&model.Settings{IdenticalNotesIgnored: tt.ignored}, []*chorus.Song{tt.song})

				if got := results[0].Blocked != ""; got != tt.blocked {
					t.Errorf("chorusResults blocked = %q, want blocked %v", results[0].Blocked, tt.blocked)
				}
			})
		}
	})
}

func TestCompareResults(t *testing.T) {
	settings := &model.Settings{
		CharterRankings: map[string]int{"harmonix": 10},
		IconRankings:    map[string]int{"rb3": 5},
		MinRequirements: []model.InstrumentRequirement{{Instrument: "guitar", MinDifficulty: difficultyExpert}},
	}
	expert := map[string][]string{"guitar": {difficultyExpert}}
	full := map[string][]string{"guitar": {difficultyEasy, difficultyMedium, difficultyHard, difficultyExpert}}

	tests := []struct {
		a    model.SearchResult
		b    model.SearchResult
		name string
		want int
	}{
		{
			name: "blocked loses to a ranked charter",
			a:    model.SearchResult{Charter: "x", Instruments: expert},
			b:    model.SearchResult{Charter: "Harmonix", Instruments: expert, Blocked: "identical notes"},
			want: -1,
		},
		{
			name: "meeting requirements beats ranking",
			a:    model.SearchResult{Charter: "x", Instruments: expert},
			b:    model.SearchResult{Charter: "Harmonix"},
			want: -1,
		},
		{
			name: "charter ranking",
			a:    model.SearchResult{Charter: "x", Instruments: expert},
			b:    model.SearchResult{Charter: "Harmonix", Instruments: expert},
			want: 1,
		},
		{
			name: "icon ranking",
			a:    model.SearchResult{Charter: "x", Icon: "RB3", Instruments: expert},
			b:    model.SearchResult{Charter: "y", Instruments: expert},
			want: -1,
		},
		{
			name: "more difficulties beats more downloads",
			a:    model.SearchResult{Charter: "x", Instruments: expert, Downloads: 300},
			b:    model.SearchResult{Charter: "y", Instruments: full},
			want: 1,
		},
		{
			name: "downloads break ties",
			a:    model.SearchResult{Charter: "x", Instruments: expert, Downloads: 30},
			b:    model.SearchResult{Charter: "y", Instruments: expert, Downloads: 3},
			want: -1,
		},
		{
			name: "tie",
			a:    model.SearchResult{Charter: "x", Instruments: expert},
			b:    model.SearchResult{Charter: "y", Instruments: expert},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compareResults(settings, &tt.a, &tt.b); got != tt.want {
				t.Errorf("compareResults() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestDeduplicateResults(t *testing.T) {
	listing := func(source model.Source, id string) []model.Listing {
		return []model.Listing{{Source: source, SourceID: id}}
	}
	results := []model.SearchResult{
		{Title: "B", Artist: "X", Listings: listing(model.SourceRhythmVerse, "b-rv"), SortValue: 1, Downloads: 5},
		{Title: "One", Artist: "X", Listings: listing(model.SourceRhythmVerse, "a-old"), SortValue: 1},
		{Title: "B", Artist: "X", Listings: listing(model.SourceChorus, "b-chorus"), SortValue: 0},
		{Title: "One", Artist: "X", Listings: listing(model.SourceRhythmVerse, "a-new"), SortValue: 9},
		{Title: "B", Artist: "X", Listings: listing(model.SourceRhythmVerse, "b-rv2"), SortValue: 2, Downloads: 3},
		{Title: "?", Artist: "X", Listings: listing(model.SourceRhythmVerse, "untitled-1")},
		{Title: "!!!", Artist: "X", Listings: listing(model.SourceRhythmVerse, "untitled-2")},
	}

	got := deduplicateResults(results)

	ids := func(result model.SearchResult) []string {
		var ids []string
		for _, l := range result.Listings {
			ids = append(ids, l.SourceID)
		}

		return ids
	}

	if len(got) != 4 || got[0].Title != "B" || got[1].Title != "One" || got[1].SortValue != 9 || got[2].Title != "?" || got[3].Title != "!!!" {
		t.Fatalf("deduplicateResults = %+v, want B, One with sort value 9, then the untitled charts apart", got)
	}

	if want := []string{"b-chorus", "b-rv", "b-rv2"}; !slices.Equal(ids(got[0]), want) || got[0].Downloads != 8 {
		t.Errorf("B listings = %v with %d downloads, want %v with 8", ids(got[0]), got[0].Downloads, want)
	}

	if want := []string{"a-new", "a-old"}; !slices.Equal(ids(got[1]), want) {
		t.Errorf("One listings = %v, want %v", ids(got[1]), want)
	}
}

func TestGroupResults(t *testing.T) {
	settings := &model.Settings{CharterRankings: map[string]int{"harmonix": 10}}
	chart := func(title string, charter string) model.SearchResult {
		return model.SearchResult{Artist: "Band", Title: title, Charter: charter, Listings: []model.Listing{{SourceID: charter}}}
	}

	tests := []struct {
		name    string
		results []model.SearchResult
		want    [][]string
	}{
		{
			name:    "different songs stay apart, in order",
			results: []model.SearchResult{chart("Two", "a"), chart("One", "b")},
			want:    [][]string{{"a"}, {"b"}},
		},
		{
			name:    "a song's charts fold into the best, regardless of title case",
			results: []model.SearchResult{chart("One", "x"), chart("one", "Harmonix"), chart("ONE", "y")},
			want:    [][]string{{"Harmonix", "x", "y"}},
		},
		{
			name:    "untitled songs stay apart",
			results: []model.SearchResult{chart("?", "x"), chart("!!!", "y")},
			want:    [][]string{{"x"}, {"y"}},
		},
		{
			name:    "a song keeps the place of its first chart",
			results: []model.SearchResult{chart("One", "x"), chart("Two", "y"), chart("One", "Harmonix")},
			want:    [][]string{{"Harmonix", "x"}, {"y"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got [][]string

			for _, res := range groupResults(settings, tt.results) {
				charters := []string{res.Charter}
				for _, other := range res.Others {
					charters = append(charters, other.Charter)
				}

				got = append(got, charters)
			}

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("groupResults() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRhythmVerseDifficulties(t *testing.T) {
	tests := []struct {
		data any
		name string
		want []string
	}{
		{name: "mixed value types", data: map[string]any{"x": true, "e": float64(1), "m": "0", "h": "true"}, want: []string{"Easy", "Hard", "Expert"}},
		{name: "empty array", data: []any{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rhythmVerseDifficulties(tt.data); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rhythmVerseDifficulties = %v, want %v", got, tt.want)
			}
		})
	}
}

// Chorus-only searches mustn't request Chorus page N for results page N, which would overlap the
// previous results page's auto-paginated Chorus pages.
func TestSourcePages(t *testing.T) {
	tests := []struct {
		name       string
		page       int
		threshold  int
		wantChorus int
		wantRV     int
	}{
		{name: "first page", threshold: 200, page: 1, wantChorus: 1, wantRV: 1},
		{name: "auto-paginated", threshold: 200, page: 3, wantChorus: 41, wantRV: 3},
		{name: "threshold not a multiple of the chorus page", threshold: 45, page: 2, wantChorus: 6, wantRV: 2},
		{name: "auto-pagination off", threshold: 0, page: 4, wantChorus: 4, wantRV: 4},
		{name: "unset page", threshold: 200, page: 0, wantChorus: 1, wantRV: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chorusPage, rvPage := sourcePages(&model.Settings{AutoPaginateThreshold: tt.threshold}, tt.page)
			if chorusPage != tt.wantChorus || rvPage != tt.wantRV {
				t.Fatalf("sourcePages(%d) = %d, %d, want %d, %d", tt.page, chorusPage, rvPage, tt.wantChorus, tt.wantRV)
			}
		})
	}
}

func TestLibraryArtists(t *testing.T) {
	s, lib := newTestService(t)
	ctx := context.Background()

	if err := s.db.CommitWrite(ctx, func(tx domain.WriteTX) error {
		for i := range 100 {
			song := &model.Song{ID: uuid.NewV7().String(), LibraryID: lib.ID, Directory: strconv.Itoa(i), Artist: "Artist " + strconv.Itoa(i), RawInstruments: "{}"}
			if err := tx.CreateSong(ctx, song); err != nil {
				return err
			}
		}

		return tx.CreateSong(ctx, &model.Song{ID: uuid.NewV7().String(), LibraryID: lib.ID, Directory: "gone", Artist: "Archived Artist", RawInstruments: "{}", Archived: true})
	}); err != nil {
		t.Fatal(err)
	}

	first, err := s.LibraryArtists(ctx, lib.ID)
	if err != nil {
		t.Fatal(err)
	}

	second, err := s.LibraryArtists(ctx, lib.ID)
	if err != nil {
		t.Fatal(err)
	}

	if len(first) != librarySampleSize || slices.Contains(first, "Archived Artist") {
		t.Fatalf("got %d artists %v, want %d live ones", len(first), first, librarySampleSize)
	}

	if !slices.IsSortedFunc(first, func(a string, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }) {
		t.Errorf("artists aren't sorted: %v", first)
	}

	// Two 60-of-100 samples matching is vanishingly unlikely.
	if slices.Equal(first, second) {
		t.Error("two calls picked the same artists")
	}
}

// One mapping serves every Chorus search: advanced fields match exactly, a query is free text, and no
// instrument is implied.
func TestChorusRequest(t *testing.T) {
	t.Parallel()

	advanced := chorusRequest(model.SearchRequest{Query: "ignored", Artist: "Rush"}, 2)
	if !advanced.Artist.Exact || advanced.Artist.Value != "Rush" || advanced.Search != "" || advanced.Page != 2 {
		t.Errorf("advanced = %+v, want an exact artist, no free text, page 2", advanced)
	}

	free := chorusRequest(model.SearchRequest{Query: "YYZ"}, 1)
	if free.Search != "YYZ" || free.Artist.Value != "" || free.Instrument != "" {
		t.Errorf("free text = %+v, want a free-text query and no instrument", free)
	}
}

// A repeated search must be served from the cache, but a failed one must be asked again.
func TestSearchCached(t *testing.T) {
	s := &Service{searchCache: cache.New[string, any]()}
	calls := 0
	load := func() (int, error) {
		calls++

		return calls, nil
	}

	_, _ = searchCached(s, "ok", load)

	if got, err := searchCached(s, "ok", load); err != nil || got != 1 || calls != 1 {
		t.Fatalf("repeat search = %d, %v after %d fetches, want the cached 1 after 1 fetch", got, err, calls)
	}

	failing := func() (int, error) {
		calls++

		return 0, errors.New("source down")
	}

	_, _ = searchCached(s, "down", failing)
	_, _ = searchCached(s, "down", failing)

	if calls != 3 {
		t.Fatalf("failed search fetched %d times, want it retried, not cached", calls-1)
	}
}

func TestSearchSources(t *testing.T) {
	// RhythmVerse searches one field; the request's other fields filter what it returns.
	t.Run("rhythmverse filters", func(t *testing.T) {
		const body = `{"data":{"songs":[
		{"file":{"download_url":"https://x/a","author":{"name":"Neversoft"}},"data":{"artist":"Band","title":"One","album":"Rise","song_id":1}},
		{"file":{"download_url":"https://x/b","author":{"name":"Other"}},"data":{"artist":"Band","title":"Two","album":"Rise","song_id":2}}
	],"records":{"total_filtered":2}}}`

		s, _ := newTestService(t)

		var form string

		s.httpClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			raw, _ := io.ReadAll(r.Body)
			form = string(raw)

			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})}

		request := model.SearchRequest{Artist: "Band", Charter: "never", Sources: []model.Source{model.SourceRhythmVerse}}

		results, _, unavailable := s.searchSources(context.Background(), &model.Settings{}, 1, request)
		if len(unavailable) != 0 {
			t.Fatalf("unavailable = %v", unavailable)
		}

		if len(results) != 1 || results[0].Title != "One" {
			t.Fatalf("results = %+v, want only One", results)
		}

		if !strings.Contains(form, "artist=band") || strings.Contains(form, "author=") {
			t.Errorf("form = %q, want artist alone", form)
		}
	})

	t.Run("filters compare normalized forms", func(t *testing.T) {
		const body = `{"data":{"songs":[
		{"file":{"download_url":"https://x/a","author":{"name":"Neversoft"}},"data":{"artist":"Blink-182","title":"One","album":"Rise","song_id":1}}
	],"records":{"total_filtered":1}}}`

		s, _ := newTestService(t)
		s.httpClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		})}

		request := model.SearchRequest{Artist: "blink 182", Charter: "Never soft", Sources: []model.Source{model.SourceRhythmVerse}}

		results, _, unavailable := s.searchSources(context.Background(), &model.Settings{}, 1, request)
		if len(unavailable) != 0 || len(results) != 1 {
			t.Fatalf("results = %+v, unavailable = %v, want the punctuation-different match kept", results, unavailable)
		}
	})
}
