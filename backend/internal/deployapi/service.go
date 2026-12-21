// Package deployapi is deploy-api (M7): the public REST API for deployments. It validates specs,
// enforces per-user limits, stores apps and revisions in its own database and asks the deployer
// (gRPC) to apply or delete them. It has no rights in the cluster. See README.md.
package deployapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployerv1 "github.com/moheddine-belhaj/mycloud/backend/gen/mycloud/deployer/v1"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployapi/store"
	"github.com/moheddine-belhaj/mycloud/backend/internal/deployspec"
	"github.com/moheddine-belhaj/mycloud/backend/internal/identity"
)

// DefaultMaxApps is the number of live apps one user may have (MAX_APPS_PER_USER).
const DefaultMaxApps = 2

// deployerTimeout bounds one deployer call, retries included.
const deployerTimeout = 10 * time.Second

// maxSecretValue matches the deployer's limit for one secret value.
const maxSecretValue = 4096

// Revision statuses, as stored and returned.
const (
	StatusPending  = "pending"
	StatusApplied  = "applied"
	StatusRejected = "rejected"
	StatusFailed   = "failed"
)

var (
	// ErrNoUsername: the account has no username yet (accounts from before M7); an admin sets it.
	ErrNoUsername = errors.New("account has no username")
	ErrAppLimit   = errors.New("app limit reached")
	ErrNotFound   = errors.New("app not found")
)

// SpecError lists every problem of a refused spec, from deploy-api's own check or from the deployer.
type SpecError struct {
	Fields deployspec.Errors
}

// Error joins the problems on one line.
func (e *SpecError) Error() string {
	return "invalid spec: " + e.Fields.Error()
}

// DeployerError is a deployer call that failed for another reason than a bad spec.
type DeployerError struct {
	Code    codes.Code
	Message string
}

// Error names the gRPC status.
func (e *DeployerError) Error() string {
	return fmt.Sprintf("deployer: %s: %s", e.Code, e.Message)
}

// Deployer is the part of the generated DeployerService client that deploy-api uses; tests fake it.
type Deployer interface {
	Apply(ctx context.Context, in *deployerv1.ApplyRequest, opts ...grpc.CallOption) (*deployerv1.ApplyResponse, error)
	Delete(ctx context.Context, in *deployerv1.DeleteRequest, opts ...grpc.CallOption) (*deployerv1.DeleteResponse, error)
	WatchStatus(ctx context.Context, in *deployerv1.WatchStatusRequest, opts ...grpc.CallOption) (grpc.ServerStreamingClient[deployerv1.WatchStatusResponse], error)
}

// Service holds deploy-api's logic; Handler exposes it over HTTP.
type Service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	deployer Deployer
	maxApps  int
	metrics  *StatusMetrics
}

// NewService returns a Service with the default app limit and unregistered status metrics.
func NewService(pool *pgxpool.Pool, deployer Deployer) *Service {
	return &Service{pool: pool, q: store.New(pool), deployer: deployer, maxApps: DefaultMaxApps, metrics: NewStatusMetrics(nil)}
}

// WithMetrics sets the status metrics (registered by cmd/deploy-api).
func (s *Service) WithMetrics(m *StatusMetrics) *Service {
	s.metrics = m
	return s
}

// WithMaxApps changes the number of live apps per user.
func (s *Service) WithMaxApps(n int) *Service {
	s.maxApps = n
	return s
}

// Deployment is one app as the API returns it.
type Deployment struct {
	App           string          `json:"app"`
	Owner         string          `json:"owner"`
	Revision      int32           `json:"revision"`
	Status        string          `json:"status"`
	StatusMessage string          `json:"statusMessage,omitempty"`
	URL           string          `json:"url,omitempty"`
	Phase         string          `json:"phase,omitempty"`
	PhaseMessage  string          `json:"phaseMessage,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
	Spec          json.RawMessage `json:"spec,omitempty"`
	Revisions     []RevisionInfo  `json:"revisions,omitempty"`
}

// RevisionInfo is one entry of an app's history.
type RevisionInfo struct {
	Revision      int32     `json:"revision"`
	Status        string    `json:"status"`
	StatusMessage string    `json:"statusMessage,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Deploy validates the spec, stores a new revision and asks the deployer to apply it. The
// revision is stored first, so every attempt is in the history with its outcome; secret values
// only travel to the deployer and are never stored here. A new app whose first deploy isn't
// applied is removed again (the attempt stays in the audit log), so it holds no slot.
func (s *Service) Deploy(ctx context.Context, who identity.Identity, rawSpec []byte, secrets map[string]string) (Deployment, error) {
	owner, err := ownerID(who)
	if err != nil {
		return Deployment{}, err
	}
	spec, err := deployspec.Parse(rawSpec)
	if err != nil {
		return Deployment{}, specError(err)
	}
	if err := checkSecrets(spec, secrets); err != nil {
		return Deployment{}, err
	}
	canonical, err := json.Marshal(spec)
	if err != nil {
		return Deployment{}, fmt.Errorf("encode spec: %w", err)
	}
	app, rev, created, err := s.storeRevision(ctx, who, owner, spec.Name, canonical)
	if errors.Is(err, ErrAppLimit) {
		s.audit(ctx, who, "deploy", spec.Name, nil, "refused", err.Error())
	}
	if err != nil {
		return Deployment{}, err
	}
	d := Deployment{App: app.Name, Owner: app.OwnerName, Revision: rev.Revision, Spec: canonical,
		CreatedAt: app.CreatedAt.Time, UpdatedAt: rev.CreatedAt.Time}

	callCtx, cancel := context.WithTimeout(ctx, deployerTimeout)
	defer cancel()
	resp, callErr := s.deployer.Apply(callCtx, &deployerv1.ApplyRequest{
		App:      &deployerv1.AppRef{User: app.OwnerName, App: app.Name},
		SpecJson: canonical,
		Revision: strconv.Itoa(int(rev.Revision)),
		Secrets:  secrets,
	})
	d.Status, d.StatusMessage, err = applyOutcome(callErr)
	if d.Status == StatusApplied {
		d.URL = resp.GetUrl()
	}
	s.finish(ctx, app, rev.Revision, d.Status, d.StatusMessage, d.URL, who, "deploy")
	if created && d.Status != StatusApplied {
		if dbErr := s.q.DeleteApp(context.WithoutCancel(ctx), app.ID); dbErr != nil {
			slog.ErrorContext(ctx, "remove app after failed first deploy", "app", app.Name, "err", dbErr)
		}
	}
	return d, err
}

// Delete asks the deployer to remove an app; the row is kept (deleted_at) for its history.
func (s *Service) Delete(ctx context.Context, who identity.Identity, name string) error {
	owner, err := ownerID(who)
	if err != nil {
		return err
	}
	app, err := s.q.GetLiveApp(ctx, store.GetLiveAppParams{OwnerID: owner, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("get app: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, deployerTimeout)
	defer cancel()
	_, callErr := s.deployer.Delete(callCtx, &deployerv1.DeleteRequest{App: &deployerv1.AppRef{User: app.OwnerName, App: app.Name}})
	outcome, msg, err := applyOutcome(callErr)
	if outcome == StatusApplied {
		if dbErr := s.q.MarkAppDeleted(ctx, app.ID); dbErr != nil {
			return fmt.Errorf("mark deleted: %w", dbErr)
		}
		outcome = "deleted"
	}
	s.audit(ctx, who, "delete", app.Name, nil, outcome, msg)
	return err
}

// List returns the caller's live apps with their latest revision.
func (s *Service) List(ctx context.Context, who identity.Identity) ([]Deployment, error) {
	owner, err := ownerID(who)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListLiveApps(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("list apps: %w", err)
	}
	out := make([]Deployment, 0, len(rows))
	for _, r := range rows {
		d := Deployment{App: r.Name, Owner: r.OwnerName, Revision: r.Revision, Status: r.Status,
			StatusMessage: r.StatusMessage, URL: r.Url, Phase: r.Phase, PhaseMessage: r.PhaseMessage,
			CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time}
		out = append(out, d)
	}
	return out, nil
}

// Get returns one live app with its latest spec and its last 20 revisions.
func (s *Service) Get(ctx context.Context, who identity.Identity, name string) (Deployment, error) {
	owner, err := ownerID(who)
	if err != nil {
		return Deployment{}, err
	}
	app, err := s.q.GetLiveApp(ctx, store.GetLiveAppParams{OwnerID: owner, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, ErrNotFound
	}
	if err != nil {
		return Deployment{}, fmt.Errorf("get app: %w", err)
	}
	revs, err := s.q.ListRevisions(ctx, app.ID)
	if err != nil || len(revs) == 0 {
		return Deployment{}, fmt.Errorf("list revisions: %w", err)
	}
	latest, err := s.q.GetRevision(ctx, store.GetRevisionParams{AppID: app.ID, Revision: revs[0].Revision})
	if err != nil {
		return Deployment{}, fmt.Errorf("get revision: %w", err)
	}
	d := Deployment{App: app.Name, Owner: app.OwnerName, Revision: latest.Revision, Status: latest.Status,
		StatusMessage: latest.StatusMessage, URL: latest.Url, CreatedAt: app.CreatedAt.Time, UpdatedAt: latest.CreatedAt.Time, Spec: latest.Spec}
	for _, r := range revs {
		d.Revisions = append(d.Revisions, RevisionInfo{Revision: r.Revision, Status: r.Status, StatusMessage: r.StatusMessage, CreatedAt: r.CreatedAt.Time})
	}
	last, err := s.q.LastPhase(ctx, store.LastPhaseParams{AppID: app.ID, Revision: latest.Revision})
	switch {
	case err == nil:
		d.Phase, d.PhaseMessage = last.Phase, last.Message
	case !errors.Is(err, pgx.ErrNoRows):
		return Deployment{}, fmt.Errorf("last phase: %w", err)
	}
	return d, nil
}

// storeRevision creates the app if needed (within the app limit) and its next revision, in one
// transaction under a per-owner lock. It uses only the transaction's connection: taking a second
// one while holding the lock can deadlock when every pooled connection waits for that lock.
func (s *Service) storeRevision(ctx context.Context, who identity.Identity, owner uuid.UUID, name string, spec []byte) (store.App, store.Revision, bool, error) {
	var app store.App
	var rev store.Revision
	created := false
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return app, rev, false, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)
	if err := q.LockOwner(ctx, owner.String()); err != nil {
		return app, rev, false, fmt.Errorf("lock owner: %w", err)
	}
	app, err = q.GetLiveApp(ctx, store.GetLiveAppParams{OwnerID: owner, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		n, cerr := q.CountLiveApps(ctx, owner)
		if cerr != nil {
			return app, rev, false, fmt.Errorf("count apps: %w", cerr)
		}
		if n >= int64(s.maxApps) {
			return app, rev, false, ErrAppLimit
		}
		app, err = q.CreateApp(ctx, store.CreateAppParams{OwnerID: owner, OwnerName: who.Name, Name: name})
		created = true
	}
	if err != nil {
		return app, rev, false, fmt.Errorf("get or create app: %w", err)
	}
	next, err := q.NextRevision(ctx, app.ID)
	if err != nil {
		return app, rev, false, fmt.Errorf("next revision: %w", err)
	}
	rev, err = q.CreateRevision(ctx, store.CreateRevisionParams{AppID: app.ID, Revision: next, Spec: spec, CreatedBy: owner})
	if err != nil {
		return app, rev, false, fmt.Errorf("create revision: %w", err)
	}
	return app, rev, created, tx.Commit(ctx)
}

// finish records the deployer's answer on the revision and in the audit log.
func (s *Service) finish(ctx context.Context, app store.App, revision int32, st, msg, url string, who identity.Identity, action string) {
	if err := s.q.SetRevisionStatus(ctx, store.SetRevisionStatusParams{AppID: app.ID, Revision: revision, Status: st, StatusMessage: msg, Url: url}); err != nil {
		slog.ErrorContext(ctx, "set revision status", "app", app.Name, "revision", revision, "err", err)
	}
	s.audit(ctx, who, action, app.Name, &revision, st, msg)
}

// audit writes one audit event to the database and to the log; it never fails the request.
func (s *Service) audit(ctx context.Context, who identity.Identity, action, app string, revision *int32, outcome, detail string) {
	slog.InfoContext(ctx, "audit", "action", action, "actor", who.Name, "actor_id", who.UserID, "app", app, "revision", revision, "outcome", outcome, "detail", detail)
	owner, _ := uuid.Parse(who.UserID)
	if err := s.q.InsertAuditEvent(context.WithoutCancel(ctx), store.InsertAuditEventParams{
		ActorID: owner, ActorName: who.Name, Action: action, App: app, Revision: revision, Outcome: outcome, Detail: detail,
	}); err != nil {
		slog.ErrorContext(ctx, "write audit event", "err", err)
	}
}

// ownerID checks the caller has a username and returns its user id.
func ownerID(who identity.Identity) (uuid.UUID, error) {
	if who.Name == "" {
		return uuid.UUID{}, ErrNoUsername
	}
	id, err := uuid.Parse(who.UserID)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("identity: %w", err)
	}
	return id, nil
}

// checkSecrets allows values only for names the spec lists; the deployer checks again.
func checkSecrets(spec *deployspec.Spec, secrets map[string]string) error {
	declared := map[string]bool{}
	for _, n := range spec.Node().Secrets {
		declared[n] = true
	}
	names := make([]string, 0, len(secrets))
	for name := range secrets {
		names = append(names, name)
	}
	slices.Sort(names)
	var fields deployspec.Errors
	for _, name := range names {
		v := secrets[name]
		switch {
		case !declared[name]:
			fields = append(fields, deployspec.FieldError{Path: "secrets." + name, Message: "not listed in the spec's secrets"})
		case v == "":
			fields = append(fields, deployspec.FieldError{Path: "secrets." + name, Message: "empty value"})
		case len(v) > maxSecretValue:
			fields = append(fields, deployspec.FieldError{Path: "secrets." + name, Message: fmt.Sprintf("value is longer than %d bytes", maxSecretValue)})
		}
	}
	if len(fields) > 0 {
		return &SpecError{Fields: fields}
	}
	return nil
}

// specError wraps deployspec's errors for the HTTP layer, with paths into the request body
// (spec.services[0].port), the same form as the deployer's violations after renameField.
func specError(err error) error {
	var errs deployspec.Errors
	if !errors.As(err, &errs) {
		return &SpecError{Fields: deployspec.Errors{{Path: "spec", Message: err.Error()}}}
	}
	fields := make(deployspec.Errors, len(errs))
	for i, fe := range errs {
		fields[i] = deployspec.FieldError{Path: "spec", Message: fe.Message}
		if fe.Path != "" {
			fields[i].Path = "spec." + fe.Path
		}
	}
	return &SpecError{Fields: fields}
}

// applyOutcome turns a deployer answer into a revision status and the error the caller sees.
// InvalidArgument becomes a SpecError with the deployer's field violations (spec_json.* → spec.*).
func applyOutcome(err error) (string, string, error) {
	if err == nil {
		return StatusApplied, "", nil
	}
	st := status.Convert(err)
	if st.Code() == codes.InvalidArgument {
		var fields deployspec.Errors
		for _, d := range st.Details() {
			if br, ok := d.(*errdetails.BadRequest); ok {
				for _, fv := range br.GetFieldViolations() {
					fields = append(fields, deployspec.FieldError{Path: renameField(fv.GetField()), Message: fv.GetDescription()})
				}
			}
		}
		if len(fields) == 0 {
			fields = deployspec.Errors{{Path: "spec", Message: st.Message()}}
		}
		return StatusRejected, st.Message(), &SpecError{Fields: fields}
	}
	return StatusFailed, st.Code().String() + ": " + st.Message(), &DeployerError{Code: st.Code(), Message: st.Message()}
}

// renameField maps the deployer's request fields onto the REST body (spec_json.x → spec.x).
func renameField(f string) string {
	switch {
	case f == "spec_json":
		return "spec"
	case len(f) > len("spec_json.") && f[:len("spec_json.")] == "spec_json.":
		return "spec." + f[len("spec_json."):]
	}
	return f
}
