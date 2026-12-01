package store

import (
	"errors"
	"testing"
)

func ptr(f float64) *float64 { return &f }

func TestCheckSurvey(t *testing.T) {
	ok := [][]SurveyQuestion{
		nil,
		{{Variable: "name", Label: "Name", Type: "text", Min: ptr(1), Max: ptr(10), Default: "web"}},
		{{Variable: "n", Label: "N", Type: "integer", Min: ptr(-5), Max: ptr(5), Default: 3.0}},
		{{Variable: "ratio", Label: "R", Type: "float", Default: 0.5}},
		{{Variable: "env", Label: "Env", Type: "choice", Choices: []string{"dev", "prod"}, Default: "dev", Required: true}},
		{{Variable: "tiers", Label: "Tiers", Type: "multichoice", Choices: []string{"a", "b"}, Default: []any{"a"}}},
		{{Variable: "notes", Label: "Notes", Type: "textarea"}, {Variable: "_x1", Label: "X", Type: "text"}},
	}
	bad := [][]SurveyQuestion{
		{{Variable: "1x", Label: "X", Type: "text"}},
		{{Variable: "a-b", Label: "X", Type: "text"}},
		{{Variable: "x", Label: "X", Type: "text"}, {Variable: "x", Label: "Y", Type: "text"}},
		{{Variable: "x", Label: " ", Type: "text"}},
		{{Variable: "x", Label: "X", Type: "password"}},
		{{Variable: "ansible_host", Label: "X", Type: "text"}},
		{{Variable: "inventory_hostname", Label: "X", Type: "text"}},
		{{Variable: "__ansible_vault", Label: "X", Type: "text"}},
		{{Variable: "x", Label: "X", Type: "text", Default: "{{ lookup('pipe', 'id') }}"}},
		{{Variable: "x", Label: "X", Type: "choice", Choices: []string{"ok", "{% raw %}"}}},
		{{Variable: "x", Label: "X", Type: "choice"}},
		{{Variable: "x", Label: "X", Type: "choice", Choices: []string{"a", "a"}}},
		{{Variable: "x", Label: "X", Type: "choice", Choices: []string{""}}},
		{{Variable: "x", Label: "X", Type: "choice", Choices: []string{"a"}, Default: "b"}},
		{{Variable: "x", Label: "X", Type: "choice", Choices: []string{"a"}, Min: ptr(1)}},
		{{Variable: "x", Label: "X", Type: "text", Choices: []string{"a"}}},
		{{Variable: "x", Label: "X", Type: "text", Min: ptr(5), Max: ptr(1)}},
		{{Variable: "x", Label: "X", Type: "text", Min: ptr(-1)}},
		{{Variable: "x", Label: "X", Type: "text", Max: ptr(3), Default: "toolong"}},
		{{Variable: "x", Label: "X", Type: "integer", Default: 1.5}},
		{{Variable: "x", Label: "X", Type: "integer", Default: "1"}},
		{{Variable: "x", Label: "X", Type: "multichoice", Choices: []string{"a"}, Default: "a"}},
	}
	for _, qs := range ok {
		if err := CheckSurvey(qs); err != nil {
			t.Errorf("CheckSurvey(%+v) = %v, want ok", qs, err)
		}
	}
	for _, qs := range bad {
		if err := CheckSurvey(qs); err == nil {
			t.Errorf("CheckSurvey(%+v) = nil, want an error", qs)
		}
	}
}

func TestSurveyAnswersAtLaunch(t *testing.T) {
	tmpl := JobTemplate{Survey: []SurveyQuestion{
		{Variable: "name", Label: "Name", Type: "text", Max: ptr(5)},
		{Variable: "count", Label: "Count", Type: "integer", Min: ptr(1), Max: ptr(3)},
		{Variable: "ratio", Label: "Ratio", Type: "float"},
		{Variable: "env", Label: "Env", Type: "choice", Choices: []string{"dev", "prod"}, Required: true},
		{Variable: "tiers", Label: "Tiers", Type: "multichoice", Choices: []string{"a", "b"}},
		{Variable: "region", Label: "Region", Type: "text", Required: true, Default: "eu"},
	}}
	vars := func(extra map[string]any) LaunchOverrides {
		v := map[string]any{"env": "dev"}
		for k, x := range extra {
			v[k] = x
		}
		return LaunchOverrides{ExtraVars: v}
	}
	ok := []LaunchOverrides{
		vars(nil),
		vars(map[string]any{"name": "web", "count": 2.0, "ratio": 0.25, "tiers": []any{"a", "b"}, "region": "us"}),
		vars(map[string]any{"name": ""}),
	}
	bad := []LaunchOverrides{
		{},                                 // env is required and has no default
		vars(map[string]any{"other": 1.0}), // not a survey var, and extraVars isn't prompted
		vars(map[string]any{"name": "toolong"}),
		vars(map[string]any{"name": 5.0}),
		vars(map[string]any{"count": 1.5}),
		vars(map[string]any{"count": 4.0}),
		vars(map[string]any{"count": "2"}),
		vars(map[string]any{"ratio": "x"}),
		vars(map[string]any{"env": "qa"}),
		vars(map[string]any{"tiers": []any{"a", "c"}}),
		vars(map[string]any{"tiers": []any{"a", "a"}}),
		vars(map[string]any{"tiers": "a"}),
		vars(map[string]any{"region": ""}),
	}
	for _, o := range ok {
		if err := o.CheckAllowed(tmpl); err != nil {
			t.Errorf("CheckAllowed(%v) = %v, want ok", o.ExtraVars, err)
		}
	}
	for _, o := range bad {
		var le *LaunchError
		if err := o.CheckAllowed(tmpl); !errors.As(err, &le) {
			t.Errorf("CheckAllowed(%v) = %v, want a LaunchError", o.ExtraVars, err)
		}
	}

	// With extraVars prompted, other vars are fine but survey answers are
	// still checked.
	tmpl.AllowOverrides = []string{"extraVars"}
	if err := vars(map[string]any{"other": 1.0}).CheckAllowed(tmpl); err != nil {
		t.Errorf("other var with extraVars prompted: %v", err)
	}
	if err := vars(map[string]any{"count": 9.0}).CheckAllowed(tmpl); err == nil {
		t.Error("bad survey answer with extraVars prompted: want an error")
	}
}
