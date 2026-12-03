package check

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

// ReportSchemaVersion is the version of the JSON document produced by
// WriteReport. It is bumped only for changes a consumer cannot ignore;
// adding an optional field does not bump it.
const ReportSchemaVersion = 1

// Report is the machine-readable form of a diagnostic run. The envelope
// around the results exists because the interesting consumers are not human:
// a report is collected from a node, carried somewhere else, and read later
// by a tool that must be able to tell which node it describes and whether it
// is recent enough to act on. A bare list of results answers neither.
type Report struct {
	// SchemaVersion identifies the document format. See ReportSchemaVersion.
	SchemaVersion int `json:"schemaVersion"`
	// Tool names the program that produced the report, so a report generated
	// in-process by another tool is not mistaken for one from the CLI.
	Tool string `json:"tool"`
	// ToolVersion is the producing program's version, when it knows it.
	ToolVersion string `json:"toolVersion,omitempty"`
	// Node is the hostname the checks ran against.
	Node string `json:"node"`
	// GeneratedAt is when the run finished, in UTC.
	GeneratedAt time.Time `json:"generatedAt"`
	// Results holds one entry per check that ran.
	Results []Result `json:"results"`
}

// NewReport wraps a set of results in an envelope stamped with the current
// host and time. The node name is best-effort: a failure to read the
// hostname leaves the field empty rather than failing the run, since a
// report with unknown provenance is still better than no report.
func NewReport(tool string, results []Result) Report {
	host, err := os.Hostname()
	if err != nil {
		host = ""
	}
	return Report{
		SchemaVersion: ReportSchemaVersion,
		Tool:          tool,
		Node:          host,
		GeneratedAt:   time.Now().UTC(),
		Results:       results,
	}
}

// Worst returns the most severe Status in the report.
func (r Report) Worst() Status { return WorstStatus(r.Results) }

// WriteReport renders a Report as indented JSON.
func WriteReport(w io.Writer, rep Report) error {
	if rep.SchemaVersion == 0 {
		rep.SchemaVersion = ReportSchemaVersion
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}

// ParseReport reads a Report and rejects documents this build cannot
// interpret. A missing schemaVersion means the input is not an rke2-doctor
// report at all -- most likely a bare results array from an older build, or
// an unrelated JSON file handed to the wrong flag.
func ParseReport(r io.Reader) (Report, error) {
	var rep Report
	dec := json.NewDecoder(r)
	if err := dec.Decode(&rep); err != nil {
		return Report{}, fmt.Errorf("parsing report: %w", err)
	}
	switch {
	case rep.SchemaVersion == 0:
		return Report{}, fmt.Errorf("not an rke2-doctor report: no schemaVersion field")
	case rep.SchemaVersion > ReportSchemaVersion:
		return Report{}, fmt.Errorf(
			"report uses schema version %d, but this build understands at most %d; upgrade the tool reading it",
			rep.SchemaVersion, ReportSchemaVersion)
	}
	return rep, nil
}

// ANSI color codes used for text report output.
const (
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
	colorReset  = "\033[0m"
)

func colorFor(s Status) string {
	switch s {
	case Pass:
		return colorGreen
	case Warn:
		return colorYellow
	case Fail:
		return colorRed
	default:
		return colorReset
	}
}

// WriteText renders results as a human-readable, grouped-by-category report.
func WriteText(w io.Writer, results []Result, color bool) {
	byCategory := map[string][]Result{}
	var categories []string
	for _, r := range results {
		if _, ok := byCategory[r.Category]; !ok {
			categories = append(categories, r.Category)
		}
		byCategory[r.Category] = append(byCategory[r.Category], r)
	}
	sort.Strings(categories)

	counts := map[Status]int{}
	for _, cat := range categories {
		fmt.Fprintf(w, "\n== %s ==\n", cat)
		for _, r := range byCategory[cat] {
			counts[r.Status]++
			label := r.Status.String()
			if color {
				label = colorFor(r.Status) + label + colorReset
			}
			fmt.Fprintf(w, "[%s] %-28s %s\n", label, r.Name, r.Message)
			if r.Remediation != "" && r.Status != Pass {
				fmt.Fprintf(w, "       -> %s\n", r.Remediation)
			}
		}
	}
	fmt.Fprintf(w, "\nSummary: %d pass, %d warn, %d fail, %d skip\n",
		counts[Pass], counts[Warn], counts[Fail], counts[Skip])
}
