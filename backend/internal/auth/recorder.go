package auth

// Recorder receives rate-limit events (M5) and new invite requests (M8) for metrics; the auth package itself
// doesn't depend on Prometheus. See README.md#metrics.
type Recorder interface {
	LoginLocked(rule string)
	RateLimitError(op string)
	InviteRequested()
}

// nopRecorder is used until WithRecorder sets a real one.
type nopRecorder struct{}

// LoginLocked does nothing.
func (nopRecorder) LoginLocked(string) {}

// RateLimitError does nothing.
func (nopRecorder) RateLimitError(string) {}

// InviteRequested does nothing.
func (nopRecorder) InviteRequested() {}
