package auth

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// inviteRequestRoutes adds the invite request endpoints (M8): anyone can ask, admins decide.
// See README.md#invite-requests.
func (h *Handler) inviteRequestRoutes(mux *http.ServeMux) {
	admin := func(f http.HandlerFunc) http.Handler { return h.RequireSession(RequireAdmin(f)) }
	mux.HandleFunc("POST /api/auth/invite-requests", h.requestInvite)
	mux.Handle("GET /api/auth/invite-requests", admin(h.listInviteRequests))
	mux.Handle("POST /api/auth/invite-requests/{id}/accept", admin(h.acceptInviteRequest))
	mux.Handle("POST /api/auth/invite-requests/{id}/decline", admin(h.declineInviteRequest))
}

type requestInviteResponse struct {
	Status string `json:"status"`
}

// requestInvite stores a request from /register after the captcha; the admin is told through
// the metric and its alert, without any of the person's data.
func (h *Handler) requestInvite(w http.ResponseWriter, r *http.Request) {
	var req InviteRequestInput
	if !decodeJSON(w, r, &req) || !h.checkCaptcha(w, r, "invite-request") {
		return
	}
	_, err := h.svc.RequestInvite(r.Context(), req)
	switch {
	case err == nil:
		h.rec.InviteRequested()
		writeJSON(w, http.StatusCreated, requestInviteResponse{Status: "pending"})
	case errors.Is(err, ErrInvalidFullName):
		writeError(w, http.StatusBadRequest, "invalid_full_name", "Enter your full name (2 to 100 characters).")
	case errors.Is(err, ErrInvalidEmail):
		writeError(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
	case errors.Is(err, ErrInvalidUsername):
		writeError(w, http.StatusBadRequest, "invalid_username",
			"Use 3 to 20 lowercase letters or digits, starting with a letter. Some names are reserved.")
	case errors.Is(err, ErrInvalidProject):
		writeError(w, http.StatusBadRequest, "invalid_project",
			"Use 3 to 20 lowercase letters or digits for the project, starting with a letter. Some names are reserved.")
	case errors.Is(err, ErrInvalidDescription):
		writeError(w, http.StatusBadRequest, "invalid_description", "Describe the project in 10 to 1000 characters.")
	case errors.Is(err, ErrInvalidStack):
		writeError(w, http.StatusBadRequest, "invalid_stack", "Pick what the project runs on.")
	case errors.Is(err, ErrInvalidRepo):
		writeError(w, http.StatusBadRequest, "invalid_repo", "Use a GitHub URL like https://github.com/you/app.")
	case errors.Is(err, ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", "This username is taken.")
	case errors.Is(err, ErrRequestPending):
		writeError(w, http.StatusConflict, "request_pending",
			"There is already an open request for this email. You'll get an answer by email.")
	default:
		internalError(w, r, err)
	}
}

// listInviteRequests answers the admin's queue of open requests.
func (h *Handler) listInviteRequests(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PendingInviteRequests(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// acceptInviteRequest creates the invite for a request; the body may set expiresInHours like
// POST /api/auth/invites. The code is in this answer only.
func (h *Handler) acceptInviteRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := requestID(w, r)
	if !ok {
		return
	}
	var req createInviteRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	ttl := DefaultInviteTTL
	if req.ExpiresInHours != nil {
		hours := *req.ExpiresInHours
		if hours < 1 || hours > int(MaxInviteTTL/time.Hour) {
			writeError(w, http.StatusBadRequest, "invalid_ttl", "expiresInHours must be between 1 and 720.")
			return
		}
		ttl = time.Duration(hours) * time.Hour
	}
	admin, _ := UserFromContext(r.Context())
	out, err := h.svc.AcceptInviteRequest(r.Context(), id, &admin.ID, ttl)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, out)
	case errors.Is(err, ErrRequestNotFound):
		writeError(w, http.StatusNotFound, "request_not_found", "This request doesn't exist or was already decided.")
	default:
		internalError(w, r, err)
	}
}

// declineInviteRequest closes a request without an invite.
func (h *Handler) declineInviteRequest(w http.ResponseWriter, r *http.Request) {
	id, ok := requestID(w, r)
	if !ok {
		return
	}
	admin, _ := UserFromContext(r.Context())
	err := h.svc.DeclineInviteRequest(r.Context(), id, &admin.ID)
	switch {
	case err == nil:
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrRequestNotFound):
		writeError(w, http.StatusNotFound, "request_not_found", "This request doesn't exist or was already decided.")
	default:
		internalError(w, r, err)
	}
}

// requestID reads the {id} path value, answering 404 when it is not a UUID.
func requestID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "request_not_found", "This request doesn't exist or was already decided.")
		return uuid.Nil, false
	}
	return id, true
}
