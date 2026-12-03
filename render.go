package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func itoa(n int) string { return strconv.Itoa(n) }

type fileInfo struct {
	Path string `json:"path"`
	Tool string `json:"tool"`
	Note string `json:"note,omitempty"`
}

type Report struct {
	Tool     string     `json:"tool"`
	Dialect  string     `json:"dialect"`
	Files    []fileInfo `json:"files"`
	Findings []Finding  `json:"findings"`
}

func toJSON(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	_ = e.Encode(v)
	return b.String()
}

func renderReport(r Report, format string) string {
	if format == "json" {
		return toJSON(r)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# zero-downtime-migrations report\n\nTool: %s | Dialect: %s | Files: %d | Findings: %d\n", r.Tool, r.Dialect, len(r.Files), len(r.Findings))
	if len(r.Findings) == 0 {
		b.WriteString("\nNo findings.\n")
		return b.String()
	}
	cur := ""
	for _, f := range r.Findings {
		if f.File != cur {
			cur = f.File
			fmt.Fprintf(&b, "\n## %s\n\n", cur)
		}
		fmt.Fprintf(&b, "- line %d %s [%s] %s\n  Fix: %s\n  `%s`\n", f.Line, f.Rule, f.Class, f.Message, f.Fix, f.Statement)
	}
	return b.String()
}

func renderPlan(p Plan, format string) string {
	if format == "json" {
		return toJSON(p)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Migration plan: %s\n\nTool: %s | Dialect: %s\n", p.File, p.Tool, p.Dialect)
	for _, ph := range p.Phases {
		fmt.Fprintf(&b, "\n## %s\n\n", ph.Name)
		if len(ph.Steps) == 0 {
			b.WriteString("- (nothing to do)\n")
		}
		for _, s := range ph.Steps {
			fmt.Fprintf(&b, "- %s line %d: %s\n  SQL: `%s`\n  Rollback: `%s`\n", s.Rule, s.Line, s.Action, s.SQL, s.Rollback)
		}
	}
	b.WriteString("\n## Deploy order\n\n")
	for _, d := range p.DeployOrder {
		b.WriteString("- " + d + "\n")
	}
	if len(p.Rollback) > 0 {
		b.WriteString("\n## Rollback (reverse order)\n\n")
		for _, d := range p.Rollback {
			b.WriteString("- " + d + "\n")
		}
	}
	for _, n := range p.ToolNotes {
		b.WriteString("\nNote: " + n + "\n")
	}
	return b.String()
}
