package api_test

import (
	"net/http/httptest"
	"testing"
)

// A template's survey lets launchers set the variables it asks for, even
// without prompting for extra vars, as long as their answers fit; it fills
// in defaults, refuses missing required answers (schedules too), and
// changing it needs use on the template's credentials.
func TestJobTemplateSurvey(t *testing.T) {
	e := newJobEnv(t)
	admin := e.c
	survey := []map[string]any{
		{"variable": "env", "label": "Environment", "type": "choice", "required": true, "choices": []string{"dev", "prod"}},
		{"variable": "count", "label": "Count", "type": "integer", "required": false, "min": 1, "max": 5, "default": 2},
		{"variable": "name", "label": "Name", "type": "text", "required": false, "max": 8},
	}
	admin.mustDo("POST", "/api/v1/job-templates", map[string]any{
		"name": unique("jt"), "jobType": "container", "executionEnvironmentId": e.ee, "command": []string{"true"},
		"survey": []map[string]any{{"variable": "ansible_host", "label": "X", "type": "text", "required": false}},
	}, 400)
	jt := admin.mustDo("POST", "/api/v1/job-templates", map[string]any{
		"name": unique("jt"), "jobType": "container", "executionEnvironmentId": e.ee, "command": []string{"true"},
		"extraVars": map[string]any{"count": 9, "base": "x"}, "survey": survey,
	}, 201)
	if got, _ := jt["survey"].([]any); len(got) != 3 {
		t.Fatalf("survey = %v, want 3 questions", jt["survey"])
	}
	jtPath := "/api/v1/job-templates/" + jt["id"].(string)

	for _, vars := range []map[string]any{
		{},                                      // env is required
		{"env": "qa"},                           // not a choice
		{"env": "dev", "count": 7},              // over max
		{"env": "dev", "count": 1.5},            // not whole
		{"env": "dev", "name": "much too long"}, // over max length
		{"env": "dev", "other": "x"},            // not in the survey, extraVars not prompted
	} {
		admin.mustDo("POST", jtPath+"/launch", map[string]any{"extraVars": vars}, 400)
	}
	admin.mustDo("POST", jtPath+"/launch", nil, 400)

	// The default fills in an unanswered question, over the template's var.
	spec := func(jobID string) map[string]any {
		r := &client{t: t, base: admin.base, bearer: e.claim(jobID)}
		resp, s := r.do("GET", "/runner/v1/jobs/"+jobID+"/spec?protocol=4&version=x", nil)
		expectStatus(t, resp, s, 200)
		v, _ := s["extraVars"].(map[string]any)
		return v
	}
	job := admin.mustDo("POST", jtPath+"/launch", map[string]any{"extraVars": map[string]any{"env": "prod"}}, 201)
	if v := spec(job["id"].(string)); v["env"] != "prod" || v["count"] != 2.0 || v["base"] != "x" {
		t.Errorf("extraVars = %v, want env=prod, the default count=2 and base=x", v)
	}
	job = admin.mustDo("POST", jtPath+"/launch", map[string]any{"extraVars": map[string]any{"env": "dev", "count": 5, "name": "web"}}, 201)
	if v := spec(job["id"].(string)); v["count"] != 5.0 || v["name"] != "web" {
		t.Errorf("extraVars = %v, want the answers", v)
	}

	// Schedules store answers; a missing required one is refused up front.
	sched := map[string]any{"name": unique("s"), "jobTemplateId": jt["id"], "cron": "0 3 * * *"}
	admin.mustDo("POST", "/api/v1/schedules", sched, 400)
	sched["overrides"] = map[string]any{"extraVars": map[string]any{"env": "dev"}}
	admin.mustDo("POST", "/api/v1/schedules", sched, 201)

	// Changing the survey needs use on the template's credentials.
	bob, bobID := newUser(t, &httptest.Server{URL: admin.base}, admin)
	cred := admin.mustDo("POST", "/api/v1/credentials", map[string]any{
		"name": unique("g"), "kind": "generic", "inputs": map[string]string{"TOKEN": "t"},
	}, 201)
	admin.mustDo("PATCH", jtPath, map[string]any{"credentialIds": []any{cred["id"]}}, 200)
	grant(admin, map[string]any{"role": "admin", "resourceType": "job_template", "resourceId": jt["id"], "userId": bobID})
	bob.mustDo("PATCH", jtPath, map[string]any{"survey": survey}, 200) // unchanged
	bob.mustDo("PATCH", jtPath, map[string]any{"survey": survey[:1]}, 403)
	bob.mustDo("PATCH", jtPath, map[string]any{"survey": []any{}}, 403)
}
