package domain

import "errors"

var (
	ErrNotFound            = errors.New("resource not found")
	ErrForbidden           = errors.New("forbidden")
	ErrInvalidInput        = errors.New("invalid input")
	ErrConflict            = errors.New("resource already exists")
	ErrActionConflict      = errors.New("action already decided or exceeds remaining order total")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrMessageTooLarge     = errors.New("message exceeds maximum length")
	ErrDuplicateTool       = errors.New("duplicate tool name")
	ErrUnknownTool         = errors.New("unknown tool")
	ErrUpstreamError       = errors.New("upstream model error")
	ErrUpstreamUnavailable = errors.New("upstream service unavailable")
)
