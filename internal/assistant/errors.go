package assistant

import "errors"

// ErrBusy reports a job refused because queueSize jobs are already waiting.
var ErrBusy = errors.New("assistant busy: job queue full")

// ErrClosed reports a job refused or abandoned because the assistant was closed.
var ErrClosed = errors.New("assistant closed")
