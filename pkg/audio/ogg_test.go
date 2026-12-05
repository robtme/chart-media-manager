package audio

import (
	"math"
	"os"
	"testing"
)

func TestOggDurationMS(t *testing.T) {
	tests := []struct {
		name    string
		granule int64
		want    int
	}{
		{name: "one second", granule: 44100, want: 1000},
		{name: "overflowing granule", granule: math.MaxInt64, want: 0},
		{name: "negative granule", granule: -1, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := buildOggPage(tt.granule, []byte("body"))

			f, err := os.Open(writeTemp(t, "song.ogg", data))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()

			got, err := oggDurationMS(f, int64(len(data)), 44100)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Errorf("oggDurationMS() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLastOggGranule(t *testing.T) {
	f, err := os.Open(writeTemp(t, "song.ogg", buildOggPage(7, []byte("body"))))
	if err != nil {
		t.Fatal(err)
	}

	if got, err := lastOggGranule(f, 32); err != nil || got != 7 {
		t.Errorf("lastOggGranule() = %d, %v, want 7", got, err)
	}

	// A read failure is an error, not an empty duration.
	_ = f.Close()

	if _, err = lastOggGranule(f, 32); err == nil {
		t.Error("lastOggGranule() on a closed file succeeded, want an error")
	}
}
