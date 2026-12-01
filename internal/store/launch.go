package store

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"dispatch-ops/internal/extravars"
	"dispatch-ops/internal/hostpattern"
)

// LaunchOverrides are the template fields a launch (or a schedule) replaces.
// Nil fields keep the template's value. They are stored as JSON on
// schedules.
type LaunchOverrides struct {
	InventoryID *uuid.UUID     `json:"inventoryId,omitempty"`
	ExtraVars   map[string]any `json:"extraVars,omitempty"`
	Limit       *string        `json:"limit,omitempty"`
	Command     []string       `json:"command,omitempty"`
	Tags        *string        `json:"tags,omitempty"`
	SkipTags    *string        `json:"skipTags,omitempty"`
}

// LaunchError is a reason a template can't be launched as asked, which the
// caller can fix (e.g. an override the template doesn't allow).
type LaunchError struct{ Msg string }

func (e *LaunchError) Error() string { return e.Msg }

// CheckAllowed returns a LaunchError if o overrides a field t doesn't
// allow to be overridden, or overrides one with a value no launcher may
// give (see CheckValues). Extra vars that only answer t's survey are
// allowed even if t doesn't prompt for extra vars, and must be answers the
// survey accepts; a required question without a default must be answered.
func (o LaunchOverrides) CheckAllowed(t JobTemplate) error {
	onlySurvey := len(t.Survey) > 0
	for k := range o.ExtraVars {
		onlySurvey = onlySurvey && isSurveyVar(t.Survey, k)
	}
	for _, f := range []struct {
		name string
		set  bool
	}{
		{"inventory", o.InventoryID != nil},
		{"extraVars", o.ExtraVars != nil && !onlySurvey},
		{"limit", o.Limit != nil},
		{"command", o.Command != nil},
		{"tags", o.Tags != nil},
		{"skipTags", o.SkipTags != nil},
	} {
		if f.set && !slices.Contains(t.AllowOverrides, f.name) {
			return &LaunchError{fmt.Sprintf("the job template does not allow overriding %q at launch", f.name)}
		}
	}
	if err := checkSurveyAnswers(t.Survey, o.ExtraVars); err != nil {
		return err
	}
	return o.CheckValues()
}

// CheckValues returns a LaunchError if o's values could reach the job's
// credentials rather than just steer the playbook:
//
//   - a limit that names a file (@path), which Ansible reads and echoes
//     into the job output;
//   - extra vars that set how or where Ansible connects (ansible_*,
//     inventory_hostname and other magic variables), or that hold Jinja or
//     a #jinja2: header, which Ansible would evaluate (see extravars.Check).
//
// Extra vars the template itself sets aren't checked: changing those needs
// the use role on the template's credentials. The runner passes the
// launcher's extra vars to Ansible marked unsafe as well, so they aren't
// templated even if a check here misses something.
func (o LaunchOverrides) CheckValues() error {
	if o.Limit != nil {
		if err := hostpattern.CheckLimit(*o.Limit); err != nil {
			return &LaunchError{err.Error()}
		}
	}
	if err := extravars.Check(o.ExtraVars); err != nil {
		return &LaunchError{err.Error()}
	}
	return nil
}

// ResolveJobConfig returns the configuration a job launched from t with o
// runs with. It returns a LaunchError if o isn't allowed or names an
// inventory that doesn't exist.
func (s *Store) ResolveJobConfig(ctx context.Context, t JobTemplate, o LaunchOverrides) (JobConfig, error) {
	return resolveJobConfig(ctx, s.pool, t, o)
}

func resolveJobConfig(ctx context.Context, db querier, t JobTemplate, o LaunchOverrides) (JobConfig, error) {
	if err := o.CheckAllowed(t); err != nil {
		return JobConfig{}, err
	}
	cfg := JobConfig{
		JobType: t.JobType, Entrypoint: t.Entrypoint, InventoryID: t.InventoryID,
		CredentialIDs: nonNilUUIDs(t.CredentialIDs), Command: t.Command, Arguments: t.Arguments,
		ExtraVars: maps.Clone(t.ExtraVars), Limit: t.Limit, Tags: t.Tags, SkipTags: t.SkipTags,
		Verbosity: t.Verbosity, TimeoutSeconds: t.TimeoutSeconds,
	}
	if cfg.ExtraVars == nil {
		cfg.ExtraVars = map[string]any{}
	}
	if o.InventoryID != nil {
		var exists bool
		if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM inventories WHERE id = $1)`, *o.InventoryID).Scan(&exists); err != nil {
			return JobConfig{}, err
		}
		if !exists {
			return JobConfig{}, &LaunchError{fmt.Sprintf("inventory %s does not exist", *o.InventoryID)}
		}
		cfg.InventoryID = o.InventoryID
	}
	maps.Copy(cfg.ExtraVars, o.ExtraVars)
	for _, q := range t.Survey {
		if _, answered := o.ExtraVars[q.Variable]; !answered && q.Default != nil {
			cfg.ExtraVars[q.Variable] = q.Default
		}
	}
	if o.Limit != nil {
		cfg.Limit = *o.Limit
	}
	// The template's own limit too, which may predate this check.
	if err := hostpattern.CheckLimit(cfg.Limit); err != nil {
		return JobConfig{}, &LaunchError{err.Error()}
	}
	if o.Command != nil {
		cfg.Command = o.Command
	}
	if o.Tags != nil {
		cfg.Tags = *o.Tags
	}
	if o.SkipTags != nil {
		cfg.SkipTags = *o.SkipTags
	}

	if t.ProjectID != nil {
		p, err := getProject(ctx, db, *t.ProjectID)
		if err != nil {
			return JobConfig{}, err
		}
		cfg.Project = &JobProject{ID: p.ID, Name: p.Name, ScmURL: p.ScmURL, ScmRef: p.ScmRef, CredentialID: p.CredentialID}
	}
	ee, err := getExecutionEnvironment(ctx, db, t.ExecutionEnvironmentID)
	if errors.Is(err, ErrNotFound) {
		return JobConfig{}, &LaunchError{"the job template's execution environment no longer exists"}
	}
	if err != nil {
		return JobConfig{}, err
	}
	cfg.ExecutionEnvironment = JobExecutionEnvironment{
		ID: ee.ID, Name: ee.Name, Image: ee.Image, PullPolicy: ee.PullPolicy, RegistryCredentialID: ee.RegistryCredentialID,
	}
	return cfg, nil
}

func nonNilUUIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
