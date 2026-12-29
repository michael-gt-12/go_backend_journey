package domain

import "errors"

var (
	ErrNotFound         = errors.New("resource not found")
	ErrForbidden        = errors.New("forbidden")
	ErrInvalidInput     = errors.New("invalid input")
	ErrDuplicateTool    = errors.New("duplicate tool name")
	ErrUnknownTool      = errors.New("unknown tool")
	ErrUpstreamError    = errors.New("upstream model error")
)
