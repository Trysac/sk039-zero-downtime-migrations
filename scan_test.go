package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// runCLI runs the CLI in-process and returns exit code, stdout and stderr.
func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

type jsonReport struct {
	Tool     string `json:"tool"`
	Dialect  string `json:"dialect"`
	Findings []struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Rule string `json:"rule"`
	} `json:"findings"`
}

func rulesOf(t *testing.T, args ...string) []string {
	t.Helper()
	_, out, _ := runCLI(append(args, "--format", "json")...)
	var r jsonReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("bad json for %v: %v\n%s", args, err, out)
	}
	res := []string{}
	for _, f := range r.Findings {
		res = append(res, strings.TrimPrefix(f.Rule, "SK039-"))
	}
	return res
}

func TestUnitRuleFixtures(t *testing.T) {
	cases := []struct {
		file    string
		dialect string
		want    []string
	}{
		{"testdata/rules/r01_pos.sql", "postgres", []string{"R01"}},
		{"testdata/rules/r01_neg.sql", "postgres", []string{}},
		{"testdata/rules/r01_neg_newtable.sql", "postgres", []string{}},
		{"testdata/rules/r02_pos.sql", "postgres", []string{"R02"}},
		{"testdata/rules/r02_pos_volatile.sql", "postgres", []string{"R02"}},
		{"testdata/rules/r02_pos_setnotnull.sql", "postgres", []string{"R02"}},
		{"testdata/rules/r02_neg.sql", "postgres", []string{}},
		{"testdata/rules/r03_pos.sql", "postgres", []string{"R03"}},
		{"testdata/rules/r03_neg.sql", "postgres", []string{}},
		{"testdata/rules/r04_pos.sql", "postgres", []string{"R04", "R04"}},
		{"testdata/rules/r04_neg.sql", "postgres", []string{}},
		{"testdata/rules/r05_pos.sql", "postgres", []string{"R05", "R05"}},
		{"testdata/rules/r05_neg.sql", "postgres", []string{}},
		{"testdata/rules/r06_pos.sql", "postgres", []string{"R06"}},
		{"testdata/rules/r06_neg.sql", "postgres", []string{}},
		{"testdata/rules/r07_pos.sql", "postgres", []string{"R07"}},
		{"testdata/rules/r07_neg.sql", "postgres", []string{}},
		{"testdata/rules/r07_neg_notx.sql", "postgres", []string{}},
		{"testdata/rules/r08_pos.sql", "postgres", []string{"R08"}},
		{"testdata/rules/r08_neg.sql", "postgres", []string{}},
		{"testdata/rules/strings_and_comments.sql", "postgres", []string{}},
		{"testdata/mysql/m_r01_neg.sql", "mysql", []string{}},
		{"testdata/mysql/m_r02_pos.sql", "mysql", []string{"R02"}},
		{"testdata/mysql/m_r03_pos.sql", "mysql", []string{"R03"}},
		{"testdata/mysql/m_r04_pos.sql", "mysql", []string{"R04"}},
		{"testdata/mysql/m_r06_neg.sql", "mysql", []string{}},
		{"testdata/clean", "postgres", []string{}},
	}
	for _, c := range cases {
		got := rulesOf(t, "check", c.file, "--dialect", c.dialect)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s (%s): got %v want %v", c.file, c.dialect, got, c.want)
		}
	}
}

func TestUnitDialectDifference(t *testing.T) {
	// CREATE INDEX without CONCURRENTLY is a postgres-only finding.
	if got := rulesOf(t, "check", "testdata/rules/r01_pos.sql", "--dialect", "mysql"); len(got) != 0 {
		t.Errorf("mysql must not report R01, got %v", got)
	}
}

func TestUnitSplitSQL(t *testing.T) {
	src := "SELECT 'a;b'; -- c;d\nSELECT $$x;y$$; /* e;f */ SELECT 1;"
	st, _ := splitSQL(src, 1, false)
	if len(st) != 3 {
		t.Fatalf("want 3 statements, got %d: %+v", len(st), st)
	}
	if st[2].line != 2 {
		t.Errorf("third statement line = %d, want 2", st[2].line)
	}
}

func TestUnitSplitTop(t *testing.T) {
	got := splitTop("ADD COLUMN a int DEFAULT f(1,2), DROP COLUMN b", ',')
	if len(got) != 2 {
		t.Fatalf("splitTop must ignore commas inside parentheses, got %q", got)
	}
}

func TestUnitMultiAction(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "V1__multi.sql")
	os.WriteFile(p, []byte("SET lock_timeout = '5s';\nALTER TABLE t ADD COLUMN a int, DROP COLUMN b;\n"), 0o644)
	got := rulesOf(t, "check", p)
	if !reflect.DeepEqual(got, []string{"R05"}) {
		t.Errorf("got %v want [R05]", got)
	}
}

func TestUnitIgnoreComment(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "V1__ignore.sql")
	os.WriteFile(p, []byte("SET lock_timeout = '5s';\n-- zdm-ignore: R05\nALTER TABLE t DROP COLUMN b;\n"), 0o644)
	if got := rulesOf(t, "check", p); len(got) != 0 {
		t.Errorf("zdm-ignore not honored: %v", got)
	}
}

func TestUnitToolDetection(t *testing.T) {
	cases := map[string]string{
		"testdata/flyway":                  "flyway",
		"testdata/goose":                   "goose",
		"testdata/sqlx":                    "sqlx",
		"testdata/liquibase/changelog.xml": "liquibase",
	}
	for p, want := range cases {
		_, out, _ := runCLI("check", p, "--format", "json")
		var r jsonReport
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		if r.Tool != want {
			t.Errorf("%s: tool %q want %q", p, r.Tool, want)
		}
	}
}

func TestUnitGooseDownIgnored(t *testing.T) {
	got := rulesOf(t, "check", "testdata/goose")
	for _, r := range got {
		if r == "R05" {
			t.Errorf("goose Down section must be ignored, got %v", got)
		}
	}
}

func TestUnitDownMigrationsSkipped(t *testing.T) {
	for _, d := range []string{"testdata/flyway", "testdata/sqlx"} {
		_, out, _ := runCLI("check", d, "--format", "json")
		var r jsonReport
		if err := json.Unmarshal([]byte(out), &r); err != nil {
			t.Fatal(err)
		}
		for _, f := range r.Findings {
			if strings.Contains(f.File, "U3__") || strings.HasSuffix(f.File, ".down.sql") {
				t.Errorf("%s: finding in undo/down file %s", d, f.File)
			}
		}
	}
}

func TestUnitLiquibase(t *testing.T) {
	cases := []struct {
		file string
		want []string
	}{
		{"testdata/liquibase/changelog.xml", []string{"R02", "R01", "R04", "R05", "R07"}},
		{"testdata/liquibase/changelog.yaml", []string{"R03", "R01"}},
		{"testdata/liquibase/formatted.sql", []string{"R01"}},
	}
	for _, c := range cases {
		got := rulesOf(t, "check", c.file)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.file, got, c.want)
		}
	}
}

func TestUnitPlanDeterministicPhases(t *testing.T) {
	_, a, _ := runCLI("plan", "testdata/rules/r03_pos.sql", "--format", "json")
	_, b, _ := runCLI("plan", "testdata/rules/r03_pos.sql", "--format", "json")
	if a != b {
		t.Fatal("plan output is not deterministic")
	}
	for _, ph := range []string{`"expand"`, `"backfill"`, `"contract"`} {
		if !strings.Contains(a, ph) {
			t.Errorf("plan missing phase %s", ph)
		}
	}
}
