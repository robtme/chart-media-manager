package cli

import (
	"context"
	"testing"

	"github.com/robtme/chart-media-manager/internal/domain"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// settingsLogic stores the server token in memory.
type settingsLogic struct {
	domain.Logic

	token string
}

func (l *settingsLogic) GetSettings(context.Context) (*model.Settings, error) {
	return &model.Settings{ServerToken: l.token}, nil
}

func (l *settingsLogic) SetSetting(_ context.Context, _ string, value string) error {
	l.token = value

	return nil
}

func TestResolveServerToken(t *testing.T) {
	tests := []struct {
		name          string
		flag          string
		env           string
		stored        string
		want          string
		wantGenerated bool
	}{
		{name: "flag wins", flag: "flag", env: "env", stored: "stored", want: "flag"},
		{name: "env without flag", env: "env", stored: "stored", want: "env"},
		{name: "stored token", stored: "stored", want: "stored"},
		{name: "neither generates", wantGenerated: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SERVER_TOKEN", tt.env)

			store := &settingsLogic{token: tt.stored}
			lg = store

			t.Cleanup(func() { lg = nil })

			got, generated, err := resolveServerToken(t.Context(), tt.flag)
			if err != nil {
				t.Fatal(err)
			}

			if generated != tt.wantGenerated {
				t.Errorf("generated = %v, want %v", generated, tt.wantGenerated)
			}

			if tt.wantGenerated {
				if got == "" || store.token != got {
					t.Errorf("token = %q, stored %q, want a persisted new token", got, store.token)
				}

				return
			}

			if got != tt.want {
				t.Errorf("token = %q, want %q", got, tt.want)
			}
		})
	}
}
