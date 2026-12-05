// Package zdm reviews SQL and Liquibase migration files for blocking operations.
package zdm

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const version = "0.1.0"

const usage = `zero-downtime-migrations reviews migration files for operations that block or break a live database.
It reads files only; it never connects to a database.

Usage:
  zero-downtime-migrations check <path> [--tool auto|flyway|liquibase|goose|sqlx] [--dialect postgres|mysql] [--format json|md]
  zero-downtime-migrations plan <file>  [--tool ...] [--dialect ...] [--format json|md]
  zero-downtime-migrations --version | --help

Exit codes: 0 no findings, 1 findings, 2 usage or input error.
`

type srcFile struct {
	rel, abs, kind, tool, note string
}

var (
	reFlyway   = regexp.MustCompile(`^[VRU][0-9._]*__.+\.sql$`)
	reFlyUndo  = regexp.MustCompile(`^U[0-9._]*__.+\.sql$`)
	reSqlx     = regexp.MustCompile(`^[0-9]+_.+\.sql$`)
	reGooseDwn = regexp.MustCompile(`(?i)^\s*--\s*\+goose\s+Down`)
	reGooseNoT = regexp.MustCompile(`(?i)^\s*--\s*\+goose\s+NO\s+TRANSACTION`)
	reSqlxNoT  = regexp.MustCompile(`(?im)^\s*--\s*no-transaction\b`)
)

// RunCLI runs the command line with args (without the program name) and returns the exit code.
func RunCLI(args []string, out, errw io.Writer) int { return run(args, out, errw) }

func fail(w io.Writer, msg string) int {
	fmt.Fprintln(w, "error: "+msg)
	return 2
}

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Fprint(out, usage)
		return 0
	case "--version", "-v":
		fmt.Fprintln(out, "zero-downtime-migrations "+version)
		return 0
	case "check", "plan":
	default:
		fmt.Fprint(errw, usage)
		return fail(errw, "unknown command "+args[0])
	}
	cmd := args[0]
	tool, dialect, format := "auto", "postgres", "md"
	var pos []string
	for i := 1; i < len(args); i++ {
		a := args[i]
		if a == "--help" || a == "-h" {
			fmt.Fprint(out, usage)
			return 0
		}
		if !strings.HasPrefix(a, "--") {
			pos = append(pos, a)
			continue
		}
		name, val, has := strings.Cut(a, "=")
		if !has {
			if i+1 >= len(args) {
				return fail(errw, "missing value for "+name)
			}
			i++
			val = args[i]
		}
		switch name {
		case "--tool":
			tool = val
		case "--dialect":
			dialect = val
		case "--format":
			format = val
		default:
			return fail(errw, "unknown flag "+name)
		}
	}
	if !contains([]string{"auto", "flyway", "liquibase", "goose", "sqlx"}, tool) {
		return fail(errw, "invalid --tool "+tool)
	}
	if !contains([]string{"postgres", "mysql"}, dialect) {
		return fail(errw, "invalid --dialect "+dialect)
	}
	if !contains([]string{"json", "md"}, format) {
		return fail(errw, "invalid --format "+format)
	}
	if len(pos) != 1 {
		return fail(errw, cmd+" needs exactly one path")
	}
	files, err := collect(pos[0], tool, cmd == "plan")
	if err != nil {
		return fail(errw, err.Error())
	}
	o := opts{dialect: dialect, tool: tool}
	var rep Report
	rep.Dialect = dialect
	var all []Finding
	for _, sf := range files {
		rep.Files = append(rep.Files, fileInfo{sf.rel, sf.tool, sf.note})
		if sf.note != "" {
			continue
		}
		fs, err := analyzeFile(sf, o)
		if err != nil {
			return fail(errw, err.Error())
		}
		all = append(all, fs...)
	}
	sortFindings(all)
	rep.Findings = all
	if rep.Findings == nil {
		rep.Findings = []Finding{}
	}
	rep.Tool = tool
	if tool == "auto" {
		rep.Tool = summaryTool(files)
	}
	if cmd == "plan" {
		fmt.Fprint(out, renderPlan(buildPlan(files[0].rel, files[0].tool, dialect, all), format))
		return 0
	}
	fmt.Fprint(out, renderReport(rep, format))
	if len(all) > 0 {
		return 1
	}
	return 0
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func summaryTool(fs []srcFile) string {
	seen := map[string]bool{}
	for _, f := range fs {
		if f.note == "" {
			seen[f.tool] = true
		}
	}
	var names []string
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	switch len(names) {
	case 0:
		return "none"
	case 1:
		return names[0]
	}
	return "mixed"
}

func readText(p string) (string, error) {
	b, err := os.ReadFile(filepath.Clean(p))
	if err != nil {
		return "", fmt.Errorf("cannot read %s", filepath.ToSlash(p))
	}
	s := strings.TrimPrefix(string(b), "ï»¿")
	return strings.ReplaceAll(s, "\r\n", "\n"), nil
}

func collect(path, tool string, single bool) ([]srcFile, error) {
	path = filepath.Clean(path)
	st, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s", filepath.ToSlash(path))
	}
	var files []srcFile
	add := func(abs, rel string, explicit bool) error {
		kind := ""
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".sql":
			kind = "sql"
		case ".xml":
			kind = "xml"
		case ".yaml", ".yml":
			kind = "yaml"
		}
		if kind == "" {
			if explicit {
				return fmt.Errorf("unsupported file type %s", rel)
			}
			return nil
		}
		src, err := readText(abs)
		if err != nil {
			return err
		}
		sf := srcFile{rel: rel, abs: abs, kind: kind}
		if kind != "sql" {
			if !strings.Contains(src, "databaseChangeLog") {
				if explicit {
					return fmt.Errorf("%s is not a Liquibase changelog", rel)
				}
				return nil
			}
			sf.tool = "liquibase"
		} else {
			sf.tool = detectTool(rel, src, tool)
			base := filepath.Base(abs)
			if sf.tool == "flyway" && reFlyUndo.MatchString(base) || strings.HasSuffix(base, ".down.sql") {
				sf.note = "down migration skipped"
			}
		}
		files = append(files, sf)
		return nil
	}
	if !st.IsDir() {
		if err := add(path, filepath.Base(path), true); err != nil {
			return nil, err
		}
		return files, nil
	}
	if single {
		return nil, fmt.Errorf("plan needs a file, not a directory")
	}
	err = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != path && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(path, p)
		return add(p, filepath.ToSlash(rel), false)
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no migration files found in %s", filepath.ToSlash(path))
	}
	return files, nil
}

func detectTool(rel, src, forced string) string {
	if forced != "auto" {
		return forced
	}
	base := filepath.Base(rel)
	switch {
	case strings.Contains(strings.ToLower(src), "-- liquibase formatted sql"):
		return "liquibase"
	case strings.Contains(src, "-- +goose"):
		return "goose"
	case reFlyway.MatchString(base) || strings.Contains(rel, "db/migration"):
		return "flyway"
	case reSqlx.MatchString(base):
		return "sqlx"
	}
	return "generic"
}

func analyzeFile(sf srcFile, o opts) ([]Finding, error) {
	src, err := readText(sf.abs)
	if err != nil {
		return nil, err
	}
	f := newCtx(sf.rel, src, o)
	switch sf.kind {
	case "xml":
		f.analyzeLB(parseXML(src))
	case "yaml":
		f.analyzeLB(parseYAML(src))
	default:
		noTx := false
		if sf.tool == "goose" {
			lines := strings.Split(src, "\n")
			for i, l := range lines {
				if reGooseNoT.MatchString(l) {
					noTx = true
				}
				if reGooseDwn.MatchString(l) {
					for j := i; j < len(lines); j++ {
						lines[j] = ""
					}
					break
				}
			}
			f.raw = lines
			src = strings.Join(lines, "\n")
		}
		if sf.tool == "sqlx" && reSqlxNoT.MatchString(src) {
			noTx = true
		}
		stmts, unitNoTx := splitSQL(src, 1, sf.tool == "liquibase")
		f.analyze(stmts)
		f.finish(unitNoTx, noTx)
	}
	return f.out, nil
}
