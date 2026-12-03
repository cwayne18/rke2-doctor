package check

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type fakeCheck struct {
	name     string
	category string
	status   Status
}

func (f fakeCheck) Name() string     { return f.name }
func (f fakeCheck) Category() string { return f.category }
func (f fakeCheck) Run(context.Context) Result {
	return Result{Name: f.name, Category: f.category, Status: f.status, Message: "test"}
}

type panickyCheck struct{}

func (panickyCheck) Name() string     { return "panicky" }
func (panickyCheck) Category() string { return "host" }
func (panickyCheck) Run(context.Context) Result {
	panic("boom")
}

func TestRegistryByCategory(t *testing.T) {
	r := NewRegistry()
	r.Register(
		fakeCheck{name: "a", category: "host", status: Pass},
		fakeCheck{name: "b", category: "cluster", status: Pass},
	)
	hostChecks := r.ByCategory("host")
	if len(hostChecks) != 1 || hostChecks[0].Name() != "a" {
		t.Fatalf("expected only check 'a', got %+v", hostChecks)
	}
	if len(r.ByCategory("")) != 2 {
		t.Fatalf("expected empty category to return all checks")
	}
}

func TestRunRecoversFromPanic(t *testing.T) {
	results := Run(context.Background(), []Check{panickyCheck{}})
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].Status != Fail {
		t.Errorf("expected a panicking check to produce Fail, got %v", results[0].Status)
	}
}

func TestWorstStatusAndExitCode(t *testing.T) {
	cases := []struct {
		results []Result
		want    Status
		code    int
	}{
		{[]Result{{Status: Pass}, {Status: Skip}}, Pass, 0},
		{[]Result{{Status: Pass}, {Status: Warn}}, Warn, 1},
		{[]Result{{Status: Warn}, {Status: Fail}, {Status: Pass}}, Fail, 2},
	}
	for _, tc := range cases {
		got := WorstStatus(tc.results)
		if got != tc.want {
			t.Errorf("WorstStatus(%+v) = %v, want %v", tc.results, got, tc.want)
		}
		if code := ExitCode(got); code != tc.code {
			t.Errorf("ExitCode(%v) = %d, want %d", got, code, tc.code)
		}
	}
}

func TestReportRoundTrips(t *testing.T) {
	results := []Result{
		{Name: "disk-space", Category: "host", Status: Fail, Message: "low disk", Remediation: "free space"},
		{Name: "swap-enabled", Category: "host", Status: Warn, Message: "swap is enabled"},
	}
	var buf bytes.Buffer
	if err := WriteReport(&buf, NewReport("rke2-doctor", results)); err != nil {
		t.Fatal(err)
	}

	// Statuses travel by name, so a consumer gating on "FAIL" keeps working
	// even if the iota ordering changes.
	var raw map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if raw["schemaVersion"] != float64(ReportSchemaVersion) {
		t.Errorf("expected schemaVersion %d, got %v", ReportSchemaVersion, raw["schemaVersion"])
	}
	first := raw["results"].([]interface{})[0].(map[string]interface{})
	if first["status"] != "FAIL" {
		t.Errorf("expected status FAIL in JSON, got %+v", first)
	}

	got, err := ParseReport(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != 2 {
		t.Fatalf("expected 2 results after round trip, got %d", len(got.Results))
	}
	if got.Results[0].Status != Fail || got.Results[1].Status != Warn {
		t.Errorf("statuses did not survive the round trip: %+v", got.Results)
	}
	if got.Worst() != Fail {
		t.Errorf("Worst() = %v, want Fail", got.Worst())
	}
	if got.Tool != "rke2-doctor" {
		t.Errorf("Tool = %q, want rke2-doctor", got.Tool)
	}
	if got.GeneratedAt.IsZero() {
		t.Error("GeneratedAt should be stamped by NewReport")
	}
}

func TestParseReportRejectsBareResultsArray(t *testing.T) {
	// What an older build emitted. It has no node or timestamp, so a consumer
	// gating an upgrade on it would be acting on unknown provenance.
	_, err := ParseReport(strings.NewReader(`[{"name":"disk-space","status":"FAIL"}]`))
	if err == nil {
		t.Fatal("expected a bare results array to be rejected")
	}
}

func TestParseReportRejectsNewerSchema(t *testing.T) {
	in := `{"schemaVersion":999,"tool":"rke2-doctor","node":"n","results":[]}`
	if _, err := ParseReport(strings.NewReader(in)); err == nil {
		t.Fatal("expected a newer schema version to be rejected")
	}
}

func TestParseStatusIsCaseInsensitive(t *testing.T) {
	for _, in := range []string{"fail", "FAIL", " Fail "} {
		got, err := ParseStatus(in)
		if err != nil {
			t.Fatalf("ParseStatus(%q): %v", in, err)
		}
		if got != Fail {
			t.Errorf("ParseStatus(%q) = %v, want Fail", in, got)
		}
	}
	if _, err := ParseStatus("bogus"); err == nil {
		t.Error("expected an unknown status name to be rejected")
	}
}

func TestWriteTextIncludesRemediationOnlyWhenNotPass(t *testing.T) {
	results := []Result{
		{Name: "ok-check", Category: "host", Status: Pass, Message: "fine", Remediation: "should not appear"},
		{Name: "bad-check", Category: "host", Status: Fail, Message: "broken", Remediation: "fix it"},
	}
	var buf bytes.Buffer
	WriteText(&buf, results, false)
	out := buf.String()
	if strings.Contains(out, "should not appear") {
		t.Errorf("remediation should be suppressed for Pass results: %s", out)
	}
	if !strings.Contains(out, "fix it") {
		t.Errorf("remediation should be shown for Fail results: %s", out)
	}
}
