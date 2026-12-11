// Package server runs the hub's HTTP listeners: it binds every configured
// address or none, serves the health endpoint and shuts down gracefully when
// its context is cancelled.
//
// The package has no notion of which network an address belongs to and does
// not treat the network as the only gate: later endpoints bring their own
// protection. GET /health is the one unauthenticated endpoint by design.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	// healthRoute is the method-qualified pattern of the health endpoint.
	healthRoute = "GET /health"

	// healthBody is the JSON document the health endpoint answers with.
	healthBody = `{"status":"ok"}`

	// readHeaderTimeout bounds how long a client may take to send its request
	// headers, so a slow client cannot hold a connection open indefinitely.
	readHeaderTimeout = 10 * time.Second

	// shutdownTimeout bounds how long in-flight requests may take to finish
	// once shutdown has begun.
	shutdownTimeout = 10 * time.Second
)

// Run binds every address in listen, serves the hub's HTTP routes on all of
// them and blocks until ctx is cancelled or a listener fails.
//
// Each address is a host:port pair; validating it (for example refusing an
// unspecified host) is the caller's job. Binding is all or none: if any
// address cannot be bound, the listeners already opened are closed and an
// error naming the failing address is returned before anything is served.
// listen must not be empty.
//
// Each bound address is logged at info level, each request at debug level.
//
// When ctx is cancelled Run stops accepting connections, waits up to ten
// seconds for in-flight requests to finish and returns nil if they did. If a
// listener fails while serving, Run shuts the others down the same way and
// returns that failure.
func Run(ctx context.Context, listen []string, log *slog.Logger) error {
	if len(listen) == 0 {
		return errors.New("server: no listen addresses")
	}

	listeners, err := bindAll(ctx, listen)
	if err != nil {
		return err
	}

	for _, listener := range listeners {
		log.Info("listening", "address", listener.Addr().String())
	}

	httpServer := &http.Server{
		Handler:           logRequests(newMux(log), log),
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	return serve(ctx, httpServer, listeners)
}

// bindAll opens a TCP listener on every address, in order. If one fails, the
// listeners already opened are closed and the error names the failing address.
func bindAll(ctx context.Context, listen []string) ([]net.Listener, error) {
	var config net.ListenConfig
	listeners := make([]net.Listener, 0, len(listen))
	for _, address := range listen {
		listener, err := config.Listen(ctx, "tcp", address)
		if err != nil {
			bindErr := fmt.Errorf("server: bind %s: %w", address, err)
			return nil, errors.Join(bindErr, closeAll(listeners))
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

// closeAll closes every listener and returns the joined close errors, or nil.
func closeAll(listeners []net.Listener) error {
	closeErrors := make([]error, 0, len(listeners))
	for _, listener := range listeners {
		closeErrors = append(closeErrors, listener.Close())
	}
	return errors.Join(closeErrors...)
}

// serve runs httpServer on every listener until ctx is cancelled or one of
// them fails, then shuts the server down and waits for every serve goroutine
// to return. It returns the serve failure, if any, else the shutdown result.
func serve(
	ctx context.Context,
	httpServer *http.Server,
	listeners []net.Listener,
) error {
	serveErrors := make(chan error, len(listeners))
	for _, listener := range listeners {
		go func() {
			serveErrors <- httpServer.Serve(listener)
		}()
	}

	var serveErr error
	remaining := len(listeners)
	select {
	case <-ctx.Done():
	case serveErr = <-serveErrors:
		remaining--
	}

	shutdownErr := shutdown(ctx, httpServer)
	for ; remaining > 0; remaining-- {
		<-serveErrors
	}

	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return fmt.Errorf("server: serve: %w", serveErr)
	}
	return shutdownErr
}

// shutdown stops httpServer from accepting connections and drains in-flight
// requests within shutdownTimeout. Connections still open after the timeout
// are closed forcibly and the timeout is returned as an error.
func shutdown(ctx context.Context, httpServer *http.Server) error {
	shutdownContext, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		shutdownTimeout,
	)
	defer cancel()

	err := httpServer.Shutdown(shutdownContext)
	if err == nil {
		return nil
	}
	if closeErr := httpServer.Close(); closeErr != nil {
		return fmt.Errorf("server: shutdown: %w", errors.Join(err, closeErr))
	}
	return fmt.Errorf("server: shutdown: %w", err)
}

// newMux builds the router for the hub's HTTP routes. A route registered for
// one method answers other methods with 405 Method Not Allowed.
func newMux(log *slog.Logger) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc(healthRoute, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(healthBody)); err != nil {
			log.Debug("write health response", "error", err)
		}
	})
	return mux
}

// logRequests wraps next so that every request is logged at debug level with
// its method, path, response status and duration once it has been served.
func logRequests(next http.Handler, log *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		log.Debug(
			"request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration", time.Since(started),
		)
	})
}

// statusRecorder is a ResponseWriter that remembers the status code written
// through it; a handler that never calls WriteHeader leaves it at 200.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

// WriteHeader records status and passes it on to the wrapped writer.
func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

// Unwrap exposes the wrapped writer to http.ResponseController.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
