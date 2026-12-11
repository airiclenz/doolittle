package assistant

import "errors"

// ErrBusy reports a job refused because queueSize jobs are already waiting.
var ErrBusy = errors.New("assistant busy: job queue full")

// ErrUnavailable reports a job refused or failed because the AI cannot be reached: the model
// server did not answer a probe, or no model server is configured.
var ErrUnavailable = errors.New("ai unavailable")

// ErrClosed reports a job refused or abandoned because the assistant was closed.
var ErrClosed = errors.New("assistant closed")
