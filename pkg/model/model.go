// Package model holds the types shared by the app, its storage, its HTTP API and the frontend.
package model

import (
	"errors"
)

var (
	// ErrMissingID is returned for a lookup without an ID.
	ErrMissingID = errors.New("id missing")
	// ErrNoResult is returned when a lookup finds nothing.
	ErrNoResult = errors.New("no result found")
)

// ProgressFunc reports a long job's progress: the song being worked on, counted from 1 of total.
type ProgressFunc func(current int, total int, song string)
