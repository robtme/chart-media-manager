package logic

import (
	"context"
	"testing"

	"github.com/robtme/chart-media-manager/pkg/model"
)

func TestOnyxPath(t *testing.T) {
	// CMM_ONYX_PATH (the Docker image's baked-in Onyx) is used as is, never installed over, and listeners
	// hear the outcome.
	t.Run("CMM_ONYX_PATH", func(t *testing.T) {
		t.Setenv("CMM_ONYX_PATH", "/opt/onyx/AppRun")

		s, _ := newTestService(t)

		var heard []model.OnyxStatus

		s.onyxMu.Lock()
		s.onOnyx = func(status model.OnyxStatus) { heard = append(heard, status) }
		s.onyxMu.Unlock()

		path, err := s.onyxPath(context.Background())
		if err != nil || path != "/opt/onyx/AppRun" {
			t.Fatalf("onyxPath = %q, %v", path, err)
		}

		if status := s.GetOnyxStatus(); status.Path != path || status.Error != "" || status.Installing {
			t.Fatalf("status = %+v", status)
		}

		if len(heard) != 2 || !heard[0].Installing || heard[1].Path != path {
			t.Fatalf("heard %+v, want installing then ready", heard)
		}
	})
}
