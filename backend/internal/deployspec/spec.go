// Package deployspec is the deployment spec v1: the one contract between the canvas, the LLM
// and the deployment services (M7). It parses a spec strictly, fills defaults, validates it
// against the platform rules and maps it onto the values of the tenant-base and tenant-app charts.
// See README.md.
package deployspec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Version is the only spec version this package accepts.
const Version = 1

// MaxSize is the largest spec accepted, in bytes.
const MaxSize = 64 << 10

// Service types a spec may contain.
const (
	TypeNode     = "node"
	TypePostgres = "postgres"
)

// Defaults filled by Parse when a field is left out.
const (
	DefaultRuntime         = "24"
	DefaultRef             = "main"
	DefaultStart           = "start"
	DefaultPort            = 3000
	DefaultPostgresVersion = "18"
)

// Spec is one app drawn on the canvas: its blocks (services) and the wires between them.
type Spec struct {
	Version  int       `json:"version"`
	Name     string    `json:"name"`
	Services []Service `json:"services"`
	Wires    []Wire    `json:"wires,omitempty"`
}

// Service is one block. Which fields apply depends on Type; the others must stay empty.
type Service struct {
	ID   string `json:"id"`
	Type string `json:"type"`

	Runtime string            `json:"runtime,omitempty"`
	Repo    string            `json:"repo,omitempty"`
	Ref     string            `json:"ref,omitempty"`
	Path    string            `json:"path,omitempty"`
	Build   string            `json:"build,omitempty"`
	Start   string            `json:"start,omitempty"`
	Port    int               `json:"port,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Secrets []string          `json:"secrets,omitempty"`
	Public  *bool             `json:"public,omitempty"`

	Version string `json:"version,omitempty"`
}

// Wire connects two blocks. In v1 the only wire is node → postgres.
type Wire struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Parse decodes a spec strictly (unknown fields and trailing data are errors), fills defaults
// and validates it. On a rule violation the error is an Errors value listing every problem.
func Parse(data []byte) (*Spec, error) {
	if len(data) > MaxSize {
		return nil, Errors{{Path: "", Message: fmt.Sprintf("spec is larger than %d bytes", MaxSize)}}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var s Spec
	if err := dec.Decode(&s); err != nil {
		return nil, Errors{{Path: "", Message: "invalid JSON: " + err.Error()}}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, Errors{{Path: "", Message: "invalid JSON: data after the spec"}}
	}
	s.ApplyDefaults()
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return &s, nil
}

// ApplyDefaults fills the fields a user may leave out, so a stored spec is always complete.
func (s *Spec) ApplyDefaults() {
	for i := range s.Services {
		svc := &s.Services[i]
		switch svc.Type {
		case TypeNode:
			svc.Runtime = orDefault(svc.Runtime, DefaultRuntime)
			svc.Ref = orDefault(svc.Ref, DefaultRef)
			svc.Start = orDefault(svc.Start, DefaultStart)
			if svc.Port == 0 {
				svc.Port = DefaultPort
			}
			if svc.Public == nil {
				public := true
				svc.Public = &public
			}
		case TypePostgres:
			svc.Version = orDefault(svc.Version, DefaultPostgresVersion)
		}
	}
}

// Node returns the node service; a valid spec has exactly one.
func (s *Spec) Node() *Service {
	return s.first(TypeNode)
}

// Postgres returns the postgres service, or nil when the spec has none.
func (s *Spec) Postgres() *Service {
	return s.first(TypePostgres)
}

// first returns the first service of a type, or nil.
func (s *Spec) first(typ string) *Service {
	for i := range s.Services {
		if s.Services[i].Type == typ {
			return &s.Services[i]
		}
	}
	return nil
}

// orDefault returns v, or def when v is empty.
func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
