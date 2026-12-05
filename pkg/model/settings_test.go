package model

import "testing"

func TestSettingsWithCleanup(t *testing.T) {
	settings := &Settings{Theme: "dark", IconRankings: map[string]int{"gh1": 1}}
	cleanup := &CleanupSettings{IconRankings: map[string]int{"rb3": 2}}

	tests := []struct {
		name        string
		cleanup     *CleanupSettings
		wantRanking string
	}{
		{name: "nil keeps the settings", wantRanking: "gh1"},
		{name: "cleanup replaces the rules", cleanup: cleanup, wantRanking: "rb3"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := settings.WithCleanup(tt.cleanup)
			if _, ok := got.IconRankings[tt.wantRanking]; !ok || got.Theme != "dark" {
				t.Errorf("WithCleanup() = %+v, want rankings with %q and the theme kept", got, tt.wantRanking)
			}
		})
	}

	if _, ok := settings.IconRankings["rb3"]; ok {
		t.Error("WithCleanup changed the receiver")
	}
}
