package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/store"
	"github.com/moheddine-belhaj/mycloud/backend/internal/auth/token"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
)

// Stacks are the setups the request form offers (frontend/src/app/_auth/stacks.ts).
var Stacks = []string{"node", "node-pg", "next", "other"}

var repoRe = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9-]+/[A-Za-z0-9._-]+?(\.git)?/?$`)

var (
	ErrInvalidFullName    = errors.New("full name must be 2 to 100 characters")
	ErrInvalidProject     = errors.New("invalid project name")
	ErrInvalidDescription = errors.New("description must be 10 to 1000 characters")
	ErrInvalidStack       = errors.New("unknown stack")
	ErrInvalidRepo        = errors.New("repository must be a GitHub URL")
	ErrRequestPending     = errors.New("this email already has an open invite request")
	ErrRequestNotFound    = errors.New("no open invite request with this id")
)

// InviteRequestInput is what the form at /register sends.
type InviteRequestInput struct {
	FullName    string `json:"fullName"`
	Email       string `json:"email"`
	Username    string `json:"username"`
	Project     string `json:"project"`
	Description string `json:"description"`
	Stack       string `json:"stack"`
	Repo        string `json:"repo"`
}

// InviteRequest is an open request as the admin sees it.
type InviteRequest struct {
	ID          uuid.UUID `json:"id"`
	FullName    string    `json:"fullName"`
	Email       string    `json:"email"`
	Username    string    `json:"username"`
	Project     string    `json:"project"`
	Description string    `json:"description"`
	Stack       string    `json:"stack"`
	Repo        string    `json:"repo,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// AcceptedRequest is the answer to accepting: the invite code (shown once) and who it is for.
type AcceptedRequest struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
	FullName  string    `json:"fullName"`
	Email     string    `json:"email"`
	Username  string    `json:"username"`
}

// normalizeInviteRequest trims and checks every field with the same rules as the form and
// the database constraints, and returns the cleaned input.
func normalizeInviteRequest(in InviteRequestInput) (InviteRequestInput, error) {
	var err error
	in.FullName = strings.Join(strings.Fields(in.FullName), " ")
	if n := utf8.RuneCountInString(in.FullName); n < 2 || n > 100 {
		return in, ErrInvalidFullName
	}
	if in.Email, err = NormalizeEmail(in.Email); err != nil {
		return in, err
	}
	if in.Username, err = NormalizeUsername(in.Username); err != nil {
		return in, err
	}
	in.Project = strings.ToLower(strings.TrimSpace(in.Project))
	if err := deployspec.CheckOwner(in.Username, in.Project); err != nil {
		var errs deployspec.Errors
		if errors.As(err, &errs) && len(errs) > 0 {
			return in, fmt.Errorf("%w: %s", ErrInvalidProject, errs[0].Message)
		}
		return in, fmt.Errorf("%w: %v", ErrInvalidProject, err)
	}
	in.Description = strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Description); n < 10 || n > 1000 {
		return in, ErrInvalidDescription
	}
	if !slices.Contains(Stacks, in.Stack) {
		return in, ErrInvalidStack
	}
	in.Repo = strings.TrimSpace(in.Repo)
	if in.Repo != "" && (len(in.Repo) > 200 || !repoRe.MatchString(in.Repo)) {
		return in, ErrInvalidRepo
	}
	return in, nil
}

// RequestInvite stores a request from the form. A username that an account already has is
// refused early (ErrUsernameTaken); one open request per email (ErrRequestPending).
func (s *Service) RequestInvite(ctx context.Context, in InviteRequestInput) (uuid.UUID, error) {
	in, err := normalizeInviteRequest(in)
	if err != nil {
		return uuid.Nil, err
	}
	taken, err := s.q.UsernameTaken(ctx, &in.Username)
	if err != nil {
		return uuid.Nil, fmt.Errorf("check username: %w", err)
	}
	if taken {
		return uuid.Nil, ErrUsernameTaken
	}
	var repo *string
	if in.Repo != "" {
		repo = &in.Repo
	}
	row, err := s.q.CreateInviteRequest(ctx, store.CreateInviteRequestParams{
		FullName: in.FullName, Email: in.Email, Username: in.Username, Project: in.Project,
		Description: in.Description, Stack: in.Stack, Repo: repo,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "invite_requests_pending_email_key" {
			return uuid.Nil, ErrRequestPending
		}
		return uuid.Nil, fmt.Errorf("create invite request: %w", err)
	}
	slog.InfoContext(ctx, "invite requested", "request_id", row.ID, "stack", in.Stack)
	return row.ID, nil
}

// PendingInviteRequests lists the open requests, oldest first.
func (s *Service) PendingInviteRequests(ctx context.Context) ([]InviteRequest, error) {
	rows, err := s.q.ListPendingInviteRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list invite requests: %w", err)
	}
	out := make([]InviteRequest, 0, len(rows))
	for _, r := range rows {
		out = append(out, InviteRequest{
			ID: r.ID, FullName: r.FullName, Email: r.Email, Username: r.Username, Project: r.Project,
			Description: r.Description, Stack: r.Stack, Repo: deref(r.Repo), CreatedAt: r.CreatedAt.Time,
		})
	}
	return out, nil
}

// AcceptInviteRequest creates an invite for an open request and links the two, in one
// transaction. The code is returned once, for the admin to send; only its hash is stored.
func (s *Service) AcceptInviteRequest(ctx context.Context, id uuid.UUID, by *uuid.UUID, ttl time.Duration) (AcceptedRequest, error) {
	if ttl < time.Hour || ttl > MaxInviteTTL {
		return AcceptedRequest{}, ErrInvalidTTL
	}
	code := token.New()
	var out AcceptedRequest
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		inv, err := q.CreateInvite(ctx, store.CreateInviteParams{
			CodeHash:  token.Hash(code),
			CreatedBy: by,
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(ttl), Valid: true},
		})
		if err != nil {
			return fmt.Errorf("create invite: %w", err)
		}
		row, err := q.AcceptInviteRequest(ctx, store.AcceptInviteRequestParams{DecidedBy: by, InviteID: &inv.ID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRequestNotFound
		}
		if err != nil {
			return fmt.Errorf("accept invite request: %w", err)
		}
		out = AcceptedRequest{Code: code, ExpiresAt: inv.ExpiresAt.Time, FullName: row.FullName, Email: row.Email, Username: row.Username}
		return nil
	})
	if err != nil {
		return AcceptedRequest{}, err
	}
	slog.InfoContext(ctx, "invite request accepted", "request_id", id, "expires_at", out.ExpiresAt)
	return out, nil
}

// DeclineInviteRequest closes an open request without an invite.
func (s *Service) DeclineInviteRequest(ctx context.Context, id uuid.UUID, by *uuid.UUID) error {
	n, err := s.q.DeclineInviteRequest(ctx, store.DeclineInviteRequestParams{DecidedBy: by, ID: id})
	if err != nil {
		return fmt.Errorf("decline invite request: %w", err)
	}
	if n == 0 {
		return ErrRequestNotFound
	}
	slog.InfoContext(ctx, "invite request declined", "request_id", id)
	return nil
}

// DeleteOldInviteRequests applies the retention of the Privacy Policy: accepted requests whose
// invite was used, and anything decided or open for more than 180 days.
func (s *Service) DeleteOldInviteRequests(ctx context.Context) (int64, error) {
	n, err := s.q.DeleteOldInviteRequests(ctx)
	if err != nil {
		return 0, fmt.Errorf("delete old invite requests: %w", err)
	}
	return n, nil
}
