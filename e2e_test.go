package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestE2EExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"check", "testdata/clean"}, 0},
		{[]string{"check", "testdata/rules/r01_pos.sql"}, 1},
		{[]string{"check", "testdata/missing.sql"}, 2},
		{[]string{"check", "testdata", "--bogus", "x"}, 2},
		{[]string{"check", "testdata/clean", "--format", "xml"}, 2},
		{[]string{"check", "testdata/clean", "--dialect", "oracle"}, 2},
		{[]string{"check", "testdata/clean", "--tool", "nope"}, 2},
		{[]string{"check"}, 2},
		{[]string{"frobnicate"}, 2},
		{[]string{}, 2},
		{[]string{"--version"}, 0},
		{[]string{"--help"}, 0},
		{[]string{"plan", "testdata/rules/r03_pos.sql"}, 0},
	}
	for _, c := range cases {
		if got, _, _ := runCLI(c.args...); got != c.want {
			t.Errorf("%v: exit %d want %d", c.args, got, c.want)
		}
	}
}

func TestE2ECreateIndexCases(t *testing.T) {
	if _, out, _ := runCLI("check", "testdata/rules/r01_pos.sql"); !strings.Contains(out, "SK039-R01") {
		t.Errorf("R01 missing in output:\n%s", out)
	}
	if code, _, _ := runCLI("check", "testdata/rules/r01_neg.sql"); code != 0 {
		t.Errorf("CONCURRENTLY index must be clean")
	}
	if code, _, _ := runCLI("check", "testdata/rules/r01_neg_newtable.sql"); code != 0 {
		t.Errorf("index on a table created in the same file must be clean")
	}
}

func TestE2EJSONKeys(t *testing.T) {
	_, out, _ := runCLI("check", "testdata/rules/r05_pos.sql", "--format", "json")
	var r map[string]any
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"tool", "dialect", "files", "findings"} {
		if _, ok := r[k]; !ok {
			t.Errorf("missing top-level key %s", k)
		}
	}
	f := r["findings"].([]any)[0].(map[string]any)
	for _, k := range []string{"file", "line", "rule", "severity", "class", "message", "fix", "statement"} {
		if _, ok := f[k]; !ok {
			t.Errorf("finding missing key %s", k)
		}
	}
}

func TestE2EDirectoryWalk(t *testing.T) {
	cases := map[string][]string{
		"testdata/flyway": {"R01", "R02"},
		"testdata/goose":  {"R04"},
		"testdata/sqlx":   {"R05"},
	}
	for d, want := range cases {
		got := rulesOf(t, "check", d)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: got %v want %v", d, got, want)
		}
	}
}

func TestE2ELiquibaseXML(t *testing.T) {
	_, out, _ := runCLI("check", "testdata/liquibase/changelog.xml")
	for _, r := range []string{"SK039-R01", "SK039-R02", "SK039-R04", "SK039-R05", "SK039-R07"} {
		if !strings.Contains(out, r) {
			t.Errorf("missing %s", r)
		}
	}
}

func TestE2EDeterministic(t *testing.T) {
	_, a, _ := runCLI("check", "testdata", "--format", "json")
	_, b, _ := runCLI("check", "testdata", "--format", "json")
	if a != b || a == "" {
		t.Fatal("output differs between runs")
	}
	_, m1, _ := runCLI("check", "testdata", "--format", "md")
	_, m2, _ := runCLI("check", "testdata", "--format", "md")
	if m1 != m2 {
		t.Fatal("markdown output differs between runs")
	}
}

func TestE2EPlanPhases(t *testing.T) {
	for _, f := range []string{"r02_pos", "r03_pos", "r04_pos", "r05_pos"} {
		code, out, _ := runCLI("plan", "testdata/rules/"+f+".sql", "--format", "json")
		if code != 0 {
			t.Errorf("%s: exit %d", f, code)
		}
		var p map[string]any
		if err := json.Unmarshal([]byte(out), &p); err != nil {
			t.Fatal(err)
		}
		ph := p["phases"].([]any)
		names := []string{}
		for _, x := range ph {
			names = append(names, x.(map[string]any)["name"].(string))
		}
		if strings.Join(names, ",") != "expand,backfill,contract" {
			t.Errorf("%s: phases %v", f, names)
		}
		for _, k := range []string{"deploy_order", "rollback", "tool_notes"} {
			if _, ok := p[k]; !ok {
				t.Errorf("%s: plan missing %s", f, k)
			}
		}
	}
	if code, _, _ := runCLI("plan", "testdata"); code != 2 {
		t.Errorf("plan on a directory must exit 2, got %d", code)
	}
}

func TestE2EForwardSlashPaths(t *testing.T) {
	_, out, _ := runCLI("check", "testdata/flyway", "--format", "json")
	if strings.Contains(out, `\\`) || !strings.Contains(out, "db/migration/V2__add_index.sql") {
		t.Errorf("paths must be relative with forward slashes:\n%s", out)
	}
}

func TestE2EMySQLDialect(t *testing.T) {
	_, out, _ := runCLI("check", "testdata/mysql/m_r03_pos.sql", "--dialect", "mysql")
	if !strings.Contains(out, "SK039-R03") {
		t.Errorf("mysql MODIFY must trigger R03:\n%s", out)
	}
}
