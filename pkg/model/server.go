package model

import (
	"errors"
	"strings"
)

// Server validation errors.
var (
	ErrServerMissingName = errors.New("server: name is required")
	ErrServerMissingURL  = errors.New("server: url is required")
)

// Server is a remote Chart Media Manager instance that this app administers over its HTTP API,
// authenticated with a server-level admin token.
type Server struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Token string `json:"token"`
}

// ServerFilter narrows a server query.
type ServerFilter struct {
	ID string `json:"-"`
}

// Validate reports whether the server has the fields required to persist it.
func (s *Server) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return ErrServerMissingName
	}

	if strings.TrimSpace(s.URL) == "" {
		return ErrServerMissingURL
	}

	return nil
}
