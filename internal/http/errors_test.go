package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/robtme/chart-media-manager/pkg/model"
	"github.com/rs/zerolog"
)

func TestLogicError(t *testing.T) {
	server := New(zerolog.Nop(), &mockLogic{}, "")

	tests := []struct {
		err  error
		name string
		want int
	}{
		{name: "no result", err: model.ErrNoResult, want: http.StatusBadRequest},
		{name: "server missing name", err: model.ErrServerMissingName, want: http.StatusBadRequest},
		{name: "server missing URL", err: model.ErrServerMissingURL, want: http.StatusBadRequest},
		{name: "wrapped validation error", err: fmt.Errorf("create: %w", model.ErrLibraryMissingName), want: http.StatusBadRequest},
		{name: "canceled", err: context.Canceled, want: statusClientClosedRequest},
		{name: "unexpected", err: errors.New("disk on fire"), want: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			statusErr, ok := errors.AsType[huma.StatusError](server.logicError("Failed", tt.err))
			if !ok || statusErr.GetStatus() != tt.want {
				t.Errorf("logicError(%v) = %v, want status %d", tt.err, statusErr, tt.want)
			}
		})
	}
}
