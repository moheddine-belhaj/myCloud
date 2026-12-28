// Command auth runs the MyCloud authentication service.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/moheddine-belhaj/mycloud/backend/config"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/keyring"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/migrations"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/password"
	"github.com/moheddine-belhaj/mycloud/backend/internal/captcha"
	"github.com/moheddine-belhaj/mycloud/backend/internal/database"
	"github.com/moheddine-belhaj/mycloud/backend/internal/health"
	"github.com/moheddine-belhaj/mycloud/backend/internal/httpserver"
	"github.com/moheddine-belhaj/mycloud/backend/internal/metrics"
	"github.com/redis/go-redis/v9"
)

// version is set at build time: -ldflags "-X main.version=sha-abc1234".
var version = "dev"

// maxConcurrentHashes limits parallel argon2id runs: 4 x 19 MiB fits the
// pod's 256 MiB memory limit with room for everything else.
const maxConcurrentHashes = 4

const usage = `usage:
  auth [serve]                                  start the HTTP server
  auth create-admin --email EMAIL --username NAME < password
                                                create an admin account
  auth set-username --email EMAIL --username NAME
                                                give an account from before M7 its username
  auth create-invite [--ttl 168h]               print a new invite code
  auth reset-2fa --email EMAIL                  remove 2FA from an account
  auth unlock --email EMAIL [--ip IP]           clear failed-login locks
`

// newLimiter connects to Redis for failed-login counters (M4); without REDIS_ADDR rate limiting is off.
// The client fails fast and never retries, so a Redis outage adds little latency (see internal/auth/README.md#rate-limiting).
func newLimiter(getenv func(string) string) (*auth.Limiter, func()) {
	addr := getenv("REDIS_ADDR")
	if addr == "" {
		return nil, func() {}
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Username:     getenv("REDIS_USER"),
		Password:     getenv("REDIS_PASSWORD"),
		DialTimeout:  500 * time.Millisecond,
		ReadTimeout:  300 * time.Millisecond,
		WriteTimeout: 300 * time.Millisecond,
		MaxRetries:   -1,
		PoolSize:     10,
	})
	return auth.NewLimiter(rdb), func() { _ = rdb.Close() }
}

// newCaptcha turns on the Turnstile check for login and register when TURNSTILE_SECRET is set (M8).
// TURNSTILE_SITE_KEY must then be set too: without it the browser shows no widget and every login fails.
func newCaptcha(getenv func(string) string) (auth.CaptchaVerifier, string, error) {
	secret, siteKey := getenv("TURNSTILE_SECRET"), getenv("TURNSTILE_SITE_KEY")
	if secret == "" {
		return nil, "", nil
	}
	if siteKey == "" {
		return nil, "", errors.New("TURNSTILE_SITE_KEY is required when TURNSTILE_SECRET is set")
	}
	return captcha.New(secret), siteKey, nil
}

// sessionCleanupEvery is how often expired sessions are deleted.
const sessionCleanupEvery = time.Hour

// totpKeyID names the key in TOTP_KEY. A future key rotation adds key 2 and
// keeps key 1 for opening older rows.
const totpKeyID = 1

// loadTOTPKeys reads the AES-256 key that encrypts TOTP seeds (base64 in
// TOTP_KEY, synced from Vault). The service refuses to start without a valid
// key: running without one would break 2FA silently.
func loadTOTPKeys(getenv func(string) string) (*keyring.Keyring, error) {
	v := getenv("TOTP_KEY")
	if v == "" {
		return nil, errors.New("TOTP_KEY is required")
	}
	kr, err := keyring.Parse(totpKeyID, v)
	if err != nil {
		return nil, fmt.Errorf("TOTP_KEY: %w", err)
	}
	return kr, nil
}

// newMux builds the router. Public routes live under /api/auth/, because the
// Ingress sends that path prefix to this service. /healthz and /readyz are
// only used by the kubelet inside the cluster. api may be nil in tests that
// only need the probes.
//
// Every route sits behind auth.Protect, which rejects cross-site POSTs.
func newMux(api *auth.Handler, checks ...health.Checker) http.Handler {
	mux := http.NewServeMux()
	health.New(checks...).Register(mux)
	mux.HandleFunc("GET /api/auth/version", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"service": "auth", "version": version})
	})
	if api != nil {
		api.Routes(mux)
	}
	return auth.Protect(mux)
}

// defaultInternalAddr is the cluster-only listener (INTERNAL_ADDR). The
// Service exposes it as port "internal"; the Ingress never routes to it.
const defaultInternalAddr = ":8081"

// newInternalMux builds the router of the internal listener: only the
// ForwardAuth endpoint that Traefik calls (M4). Probes, the public API and
// everything else stay on the main listener.
func newInternalMux(verify http.Handler) http.Handler {
	mux := http.NewServeMux()
	// Any method: Traefik calls it with GET, and the method of the original
	// request (X-Forwarded-Method) is what Verify checks.
	mux.Handle("/verify", verify)
	return mux
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		slog.Error("auth failed", "err", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve":
		slog.SetDefault(slog.New(slog.NewJSONHandler(stdout, nil)).With("service", "auth"))
		return serve()
	case "create-admin", "set-username", "create-invite", "reset-2fa", "unlock":
		// Logs go to stderr so stdout only carries the command's result.
		slog.SetDefault(slog.New(slog.NewJSONHandler(stderr, nil)).With("service", "auth", "command", cmd))
		return runCLI(cmd, args, stdin, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	totpKeys, err := loadTOTPKeys(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	svc := auth.NewService(pool, password.NewHasher(password.DefaultParams, maxConcurrentHashes)).
		WithTOTP(totpKeys, os.Getenv("TOTP_ISSUER"))

	// Apply the schema in the background: the server starts right away
	// (liveness OK) and /readyz reports "migrations: fail" until it is done.
	// Session cleanup starts once the tables exist and runs until shutdown.
	migrator := database.NewMigrator(pool, migrations.FS)
	go func() {
		migrator.RunWithRetry(ctx)
		svc.RunSessionCleanup(ctx, sessionCleanupEvery)
	}()

	limiter, closeLimiter := newLimiter(os.Getenv)
	defer closeLimiter()
	if limiter == nil {
		slog.Warn("rate limiting off: REDIS_ADDR is empty")
	}
	reg := metrics.New(version)
	reg.WatchPool(func() metrics.PoolStats { return pool.Stat() })
	captchaCheck, siteKey, err := newCaptcha(os.Getenv)
	if err != nil {
		return err
	}
	if captchaCheck == nil {
		slog.Warn("captcha off: TURNSTILE_SECRET is empty")
	}
	api := auth.NewHandler(svc).WithLimiter(limiter).WithRecorder(newAuthMetrics(reg.Registerer())).
		WithCaptcha(captchaCheck, siteKey)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           reg.Instrument(newMux(api, database.Checker{Pool: pool}, migrator)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	internalAddr := os.Getenv("INTERNAL_ADDR")
	if internalAddr == "" {
		internalAddr = defaultInternalAddr
	}
	internal := &http.Server{
		Addr:    internalAddr,
		Handler: reg.Instrument(newInternalMux(http.HandlerFunc(api.Verify))),
		// Traefik sends no body and keeps connections open between requests.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	// Only the key ID is logged, never the key.
	slog.Info("listening", "addr", cfg.Addr, "internal_addr", internalAddr, "metrics_addr", cfg.MetricsAddr, "version", version, "totp_key_id", totpKeys.CurrentID())
	return httpserver.RunAll(ctx, cfg.ShutdownTimeout, srv, internal, reg.Server(cfg.MetricsAddr))
}
