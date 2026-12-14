package auth

// Recorder receives rate-limit events for metrics (M5); the auth package itself
// doesn't depend on Prometheus. See README.md#metrics.
type Recorder interface {
	LoginLocked(rule string)
	RateLimitError(op string)
}

// nopRecorder is used until WithRecorder sets a real one.
type nopRecorder struct{}

// LoginLocked does nothing.
func (nopRecorder) LoginLocked(string) {}

// RateLimitError does nothing.
func (nopRecorder) RateLimitError(string) {}
