package http

import (
	"context"
	"errors"
	"fmt"

	"github.com/danielgtaylor/huma/v2"
	"github.com/robtme/chart-media-manager/pkg/model"
)

// badRequestErrors are caller mistakes whose message is safe to return and tells the caller what to fix.
var badRequestErrors = []error{
	model.ErrLibraryArchiveOverlap,
	model.ErrLibraryInvalidType,
	model.ErrLibraryMissingName,
	model.ErrLibraryMissingPath,
	model.ErrLibraryMissingServer,
	model.ErrLibraryMissingURL,
	model.ErrLibraryPathHasSongs,
	model.ErrLibraryPathInUse,
	model.ErrLibraryUnsupported,
	model.ErrMissingID,
	model.ErrServerMissingName,
	model.ErrServerMissingURL,
	model.ErrSongMissingDirectory,
	model.ErrSongMissingLibraryID,
	model.ErrSongNoChart,
}

// NotFoundDetail is the detail of the 400 a missing row answers with; the client maps it back to model.ErrNoResult.
const NotFoundDetail = "Not found"

// statusClientClosedRequest is nginx's non-standard status for a request the client abandoned.
const statusClientClosedRequest = 499

// logicError maps an error from the logic layer onto the closest HTTP status. Only the handler's
// summary reaches the client on a 500; the cause is logged, since storage errors name tables and paths.
// A missing row is a 400, never a 404, so callers can tell it apart from a wrong URL.
func (s *Server) logicError(summary string, err error) error {
	switch {
	case errors.Is(err, model.ErrNoResult):
		return huma.Error400BadRequest(NotFoundDetail)
	case errors.Is(err, context.Canceled):
		// The client hung up, so nobody is left to read the response.
		s.logger.Debug().Str("summary", summary).Msg("Request cancelled by client")

		return huma.NewError(statusClientClosedRequest, "Client closed request")
	}

	for _, target := range badRequestErrors {
		if errors.Is(err, target) {
			return huma.Error400BadRequest(fmt.Sprintf("%s: %s", summary, target.Error()))
		}
	}

	s.logger.Error().Err(err).Str("summary", summary).Msg("Request failed")

	return huma.Error500InternalServerError(summary)
}
