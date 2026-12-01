package store

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"dispatch-ops/internal/extravars"
)

// SurveyQuestion is one question of a job template's survey: a launcher's
// answer sets the extra var Variable. Min and Max bound a text answer's
// length, or a number's value. Choices are the answers a choice or
// multichoice question accepts. A nil Default means none.
type SurveyQuestion struct {
	Variable    string   `json:"variable"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Required    bool     `json:"required"`
	Min         *float64 `json:"min,omitempty"`
	Max         *float64 `json:"max,omitempty"`
	Default     any      `json:"default,omitempty"`
	Choices     []string `json:"choices,omitempty"`
}

var identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// CheckSurvey returns an error, meant for the template's editor, if qs
// isn't a survey a launcher could answer.
func CheckSurvey(qs []SurveyQuestion) error {
	seen := map[string]bool{}
	for _, q := range qs {
		name := q.Variable
		if !identifier.MatchString(name) {
			return fmt.Errorf("survey variable %q must be a valid variable name (letters, digits and _, not starting with a digit)", name)
		}
		if seen[name] {
			return fmt.Errorf("survey variable %q is asked twice", name)
		}
		seen[name] = true
		if strings.TrimSpace(q.Label) == "" {
			return fmt.Errorf("survey question %q needs a label", name)
		}
		choice := q.Type == "choice" || q.Type == "multichoice"
		switch q.Type {
		case "text", "textarea", "integer", "float", "choice", "multichoice":
		default:
			return fmt.Errorf("survey question %q has unknown type %q", name, q.Type)
		}
		if choice && len(q.Choices) == 0 {
			return fmt.Errorf("survey question %q needs choices", name)
		}
		if !choice && len(q.Choices) > 0 {
			return fmt.Errorf("survey question %q is a %s question; only choice questions have choices", name, q.Type)
		}
		for i, c := range q.Choices {
			if strings.TrimSpace(c) == "" || slices.Contains(q.Choices[:i], c) {
				return fmt.Errorf("survey question %q has an empty or repeated choice", name)
			}
		}
		if choice && (q.Min != nil || q.Max != nil) {
			return fmt.Errorf("survey question %q is a choice question; min and max are for text and numbers", name)
		}
		if q.Min != nil && q.Max != nil && *q.Min > *q.Max {
			return fmt.Errorf("survey question %q has a min greater than its max", name)
		}
		if (q.Type == "text" || q.Type == "textarea") && q.Min != nil && *q.Min < 0 {
			return fmt.Errorf("survey question %q has a negative min length", name)
		}
		// Launchers send the answer as an extra var, which may not be
		// refused (ansible_*, Jinja…); check the name, default and choices
		// as one would be.
		if err := extravars.Check(map[string]any{name: q.Default}); err != nil {
			return fmt.Errorf("survey question %q: %w", name, err)
		}
		if err := extravars.Check(map[string]any{name: anySlice(q.Choices)}); err != nil {
			return fmt.Errorf("survey question %q: %w", name, err)
		}
		if q.Default != nil {
			if err := q.checkAnswer(q.Default); err != nil {
				return fmt.Errorf("survey question %q's default %w", name, err)
			}
		}
	}
	return nil
}

// checkSurveyAnswers returns a LaunchError if vars hold an answer to a
// question of qs that the question doesn't accept, or leave a required
// question without a default unanswered.
func checkSurveyAnswers(qs []SurveyQuestion, vars map[string]any) error {
	for _, q := range qs {
		v, ok := vars[q.Variable]
		if !ok {
			if q.Required && q.Default == nil {
				return &LaunchError{fmt.Sprintf("survey question %q (%s) is required", q.Variable, q.Label)}
			}
			continue
		}
		if err := q.checkAnswer(v); err != nil {
			return &LaunchError{fmt.Sprintf("survey answer for %q %s", q.Variable, err)}
		}
	}
	return nil
}

// isSurveyVar reports whether name is a variable qs asks for.
func isSurveyVar(qs []SurveyQuestion, name string) bool {
	return slices.ContainsFunc(qs, func(q SurveyQuestion) bool { return q.Variable == name })
}

// checkAnswer returns why q doesn't accept v, as decoded from JSON, as the
// end of a sentence ("must be …").
func (q SurveyQuestion) checkAnswer(v any) error {
	switch q.Type {
	case "text", "textarea":
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("must be a string")
		}
		if s == "" {
			if q.Required {
				return fmt.Errorf("is required")
			}
			return nil
		}
		return q.inRange(float64(utf8.RuneCountInString(s)), " characters long")
	case "integer", "float":
		n, ok := v.(float64)
		if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
			return fmt.Errorf("must be a number")
		}
		if q.Type == "integer" && n != math.Trunc(n) {
			return fmt.Errorf("must be a whole number")
		}
		return q.inRange(n, "")
	case "choice":
		if s, ok := v.(string); !ok || !slices.Contains(q.Choices, s) {
			return fmt.Errorf("must be one of %s", quoted(q.Choices))
		}
	case "multichoice":
		list, ok := v.([]any)
		if !ok {
			return fmt.Errorf("must be a list of choices")
		}
		if q.Required && len(list) == 0 {
			return fmt.Errorf("is required")
		}
		for i, x := range list {
			s, ok := x.(string)
			if !ok || !slices.Contains(q.Choices, s) {
				return fmt.Errorf("must hold only %s", quoted(q.Choices))
			}
			if slices.Contains(list[:i], x) {
				return fmt.Errorf("holds %q twice", s)
			}
		}
	default:
		return fmt.Errorf("can't be checked: unknown question type %q", q.Type)
	}
	return nil
}

func (q SurveyQuestion) inRange(n float64, unit string) error {
	if q.Min != nil && n < *q.Min {
		return fmt.Errorf("must be at least %g%s", *q.Min, unit)
	}
	if q.Max != nil && n > *q.Max {
		return fmt.Errorf("must be at most %g%s", *q.Max, unit)
	}
	return nil
}

func quoted(ss []string) string {
	q := make([]string, len(ss))
	for i, s := range ss {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, ", ")
}

func anySlice(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
