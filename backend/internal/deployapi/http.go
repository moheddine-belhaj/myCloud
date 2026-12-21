package deployapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"

	"google.golang.org/grpc/codes"

	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
)

// maxBodyBytes caps a request: a spec is at most 64 KiB, secrets add a little.
const maxBodyBytes = 128 << 10

// appNameRe is the app name format; anything else in the path is simply not found.
var appNameRe = regexp.MustCompile(`^[a-z][a-z0-9]{2,19}$`)

// Handler serves deploy-api's REST routes under /api/deployments (see README.md).
type Handler struct {
	svc     *Service
	version string
}

// NewHandler wraps a Service.
func NewHandler(svc *Service, version string) *Handler {
	return &Handler{svc: svc, version: version}
}

// deployRequest is the body of POST /api/deployments.
type deployRequest struct {
	Spec    json.RawMessage   `json:"spec"`
	Secrets map[string]string `json:"secrets,omitempty"`
}

// errorResponse is every error body: a stable key for code, a sentence for people, and for
// spec errors the list of fields.
type errorResponse struct {
	Error   string                  `json:"error"`
	Message string                  `json:"message"`
	Fields  []deployspec.FieldError `json:"fields,omitempty"`
}

// Routes registers the API. Every route needs the ForwardAuth identity; _version and _schema
// start with "_" so they can never collide with an app name.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/deployments/_version", h.versionInfo)
	mux.HandleFunc("GET /api/deployments/_schema", h.schema)
	mux.Handle("GET /api/deployments/_whoami", identity.Require(http.HandlerFunc(whoami)))
	mux.Handle("GET /api/deployments", identity.Require(http.HandlerFunc(h.list)))
	mux.Handle("POST /api/deployments", identity.Require(http.HandlerFunc(h.deploy)))
	mux.Handle("GET /api/deployments/{name}", identity.Require(http.HandlerFunc(h.get)))
	mux.Handle("GET /api/deployments/{name}/events", identity.Require(http.HandlerFunc(h.events)))
	mux.Handle("DELETE /api/deployments/{name}", identity.Require(http.HandlerFunc(h.delete)))
}

// Protect rejects cross-origin writes (Go's CrossOriginProtection), as a second line behind auth's /verify.
func Protect(next http.Handler) http.Handler {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusForbidden, "cross_origin", "Cross-origin requests are not allowed.")
	}))
	return cop.Handler(next)
}

// versionInfo answers which build runs.
func (h *Handler) versionInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"service": "deploy-api", "version": h.version})
}

// schema serves the spec's JSON Schema, for the canvas and editors.
func (h *Handler) schema(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/schema+json")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write(deployspec.Schema())
}

// list answers GET /api/deployments: the caller's apps.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	who, _ := identity.FromContext(r.Context())
	apps, err := h.svc.List(r.Context(), who)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": apps})
}

// deploy answers POST /api/deployments: 202 once the deployer accepted the revision.
func (h *Handler) deploy(w http.ResponseWriter, r *http.Request) {
	var req deployRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Spec) == 0 {
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "invalid_spec", Message: "The body needs a spec.",
			Fields: []deployspec.FieldError{{Path: "spec", Message: "required"}}})
		return
	}
	who, _ := identity.FromContext(r.Context())
	d, err := h.svc.Deploy(r.Context(), who, req.Spec, req.Secrets)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, d)
}

// get answers GET /api/deployments/{name}.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !appNameRe.MatchString(name) {
		h.fail(w, r, ErrNotFound)
		return
	}
	who, _ := identity.FromContext(r.Context())
	d, err := h.svc.Get(r.Context(), who, name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// delete answers DELETE /api/deployments/{name}: 202 once the deployer accepted it.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !appNameRe.MatchString(name) {
		h.fail(w, r, ErrNotFound)
		return
	}
	who, _ := identity.FromContext(r.Context())
	if err := h.svc.Delete(r.Context(), who, name); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"app": name, "status": "deleting"})
}

// fail maps service errors to HTTP answers; the table is in README.md.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var specErr *SpecError
	var depErr *DeployerError
	switch {
	case errors.Is(err, ErrNoUsername):
		writeError(w, http.StatusConflict, "username_required", "Your account has no username yet. Ask an admin to set one.")
	case errors.Is(err, ErrAppLimit):
		writeError(w, http.StatusConflict, "app_limit", "You have reached the number of apps you may deploy. Delete one first.")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "No such app.")
	case errors.As(err, &specErr):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: "invalid_spec", Message: "The spec has problems.", Fields: specErr.Fields})
	case errors.As(err, &depErr):
		h.deployerFailed(w, r, depErr)
	default:
		if r.Context().Err() != nil {
			return
		}
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong. Try again later.")
	}
}

// deployerFailed answers a deployer problem: a feature it doesn't have yet, unreachable, or something else.
func (h *Handler) deployerFailed(w http.ResponseWriter, r *http.Request, e *DeployerError) {
	slog.WarnContext(r.Context(), "deployer call failed", "code", e.Code.String(), "msg", e.Message)
	switch e.Code {
	case codes.Unimplemented:
		writeError(w, http.StatusNotImplemented, "not_implemented", "This is not available yet.")
	case codes.Unavailable, codes.DeadlineExceeded:
		writeError(w, http.StatusServiceUnavailable, "deployer_unavailable", "The deployer is not reachable. Try again in a minute.")
	default:
		writeError(w, http.StatusBadGateway, "deployer_error", "The deployer refused the request. Try again later.")
	}
}

// decodeJSON reads exactly one JSON object of at most maxBodyBytes, with no unknown fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the body as application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "The request body is too large.")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid_json", "The request body is not valid JSON for this endpoint.")
		return false
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "The request body must contain a single JSON object.")
		return false
	}
	return true
}

// writeError sends an error body.
func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, errorResponse{Error: code, Message: msg})
}

// writeJSON sends v as JSON, never cached.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// whoami answers the identity ForwardAuth attached to the request: a check that strip-identity
// and forwardauth work (M4), here since the old api service is gone (M7 PR 6).
func whoami(w http.ResponseWriter, r *http.Request) {
	id, _ := identity.FromContext(r.Context())
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, id)
}
