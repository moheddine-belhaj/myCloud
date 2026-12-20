// Package identity reads the caller identity that Traefik ForwardAuth adds to
// protected requests. See README.md for the trust model.
package identity

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/google/uuid"
)

// Headers set by auth /verify and copied by Traefik onto the forwarded request.
const (
	HeaderUserID   = "X-User-Id"
	HeaderUserRole = "X-User-Role"
	// HeaderUserName is the username (M7); absent for accounts that have none yet.
	HeaderUserName = "X-User-Name"
)

// Roles a request can carry.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// Identity is the authenticated caller of a request.
type Identity struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
	// Name is the username, the owner part of tenant names; empty until the account has one.
	Name string `json:"name,omitempty"`
}

type ctxKey struct{}

// FromRequest returns the identity from the ForwardAuth headers; ok is false if they are missing or
// malformed. A present but malformed X-User-Name makes the whole identity invalid.
func FromRequest(r *http.Request) (Identity, bool) {
	id, role, name := r.Header.Get(HeaderUserID), r.Header.Get(HeaderUserRole), r.Header.Get(HeaderUserName)
	if _, err := uuid.Parse(id); err != nil || (role != RoleUser && role != RoleAdmin) {
		return Identity{}, false
	}
	if name != "" && !nameRe.MatchString(name) {
		return Identity{}, false
	}
	return Identity{UserID: id, Role: role, Name: name}, true
}

// nameRe is the username format auth enforces (deployspec.CheckUser); reserved names never get this far.
var nameRe = regexp.MustCompile(`^[a-z][a-z0-9]{2,19}$`)

// FromContext returns the identity stored by Require.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(ctxKey{}).(Identity)
	return id, ok
}

// Require answers 401 when a request has no valid identity, otherwise stores it in the request context.
func Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := FromRequest(r)
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthenticated", "message": "Log in first."})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}
