package assistant

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// Status says whether the AI can take jobs.
type Status string

const (
	// StatusDisabled is an assistant with no model server configured.
	StatusDisabled Status = "disabled"
	// StatusAvailable is a model server that answered the last probe.
	StatusAvailable Status = "available"
	// StatusUnavailable is a model server that failed the last probe, or one not yet probed.
	StatusUnavailable Status = "unavailable"
)

const (
	// probeTimeout bounds one probe of the model server.
	probeTimeout = 5 * time.Second
	// modelsPath is the model list below the endpoint that a probe GETs.
	modelsPath = "/v1/models"
)

// Status returns the status the last probe recorded: StatusUnavailable before the first
// probe, and always StatusDisabled for an assistant made by Disabled.
func (a *Assistant) Status() Status {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	return a.status
}

// Check probes the model server now and records the result as the assistant's Status. It
// returns nil when the server answers and an error wrapping ErrUnavailable, with the reason,
// when it does not. When ctx ends before the probe does, it records nothing and returns
// ctx's error. On an assistant made by Disabled it does nothing and returns nil.
//
// The first probe's result is logged, and after it each change of status: `ai available`
// at info, `ai unavailable` at warn with the reason.
func (a *Assistant) Check(ctx context.Context) error {
	if a.isDisabled {
		return nil
	}
	return a.probe(ctx)
}

// probe asks the model server for its model list and records whether it answered. It
// returns nil, an error wrapping ErrUnavailable, or ctx's error when ctx ended first, in
// which case nothing is recorded.
func (a *Assistant) probe(ctx context.Context) error {
	err := listModels(ctx, a.server.endpoint, a.server.apiKey)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	a.record(err)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return nil
}

// record sets the status from a probe's outcome, a nil reason meaning the server answered,
// and logs the first outcome and every change after it.
func (a *Assistant) record(reason error) {
	status := StatusAvailable
	if reason != nil {
		status = StatusUnavailable
	}

	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	isLogged := !a.hasProbed || a.status != status
	a.hasProbed = true
	a.status = status
	if !isLogged {
		return
	}
	// Logged under the lock, so the lines keep the order of the changes they report.
	if reason != nil {
		a.logger.Warn("ai unavailable", slog.Any("reason", reason))
	} else {
		a.logger.Info("ai available")
	}
}

// listModels GETs the model list at endpoint with apiKey as the bearer token, giving up
// after probeTimeout. Any transport error, timeout or non-2xx answer is an error; none of
// them carries the key.
func listModels(ctx context.Context, endpoint, apiKey string) error {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	url := strings.TrimRight(endpoint, "/") + modelsPath
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("build model list request: %w", err)
	}
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("list models: %w", err)
	}
	// The list itself is not read: an answer is all a probe needs.
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("list models: %s", response.Status)
	}
	return nil
}
