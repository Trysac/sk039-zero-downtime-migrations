package main

import (
	"regexp"
	"sort"
	"strings"
)

// Finding is one problem found in a migration file.
type Finding struct {
	File      string `json:"file"`
	Line      int    `json:"line"`
	Rule      string `json:"rule"`
	Severity  string `json:"severity"`
	Class     string `json:"class"`
	Message   string `json:"message"`
	Fix       string `json:"fix"`
	Statement string `json:"statement"`

	tbl, col, obj, typ, full string
}

type ruleMeta struct{ sev, class string }

var metas = map[string]ruleMeta{
	"SK039-R01": {"error", "blocking"},
	"SK039-R02": {"error", "blocking"},
	"SK039-R03": {"error", "blocking"},
	"SK039-R04": {"error", "breaking"},
	"SK039-R05": {"error", "destructive"},
	"SK039-R06": {"error", "blocking"},
	"SK039-R07": {"warning", "risky"},
	"SK039-R08": {"warning", "risky"},
}

type opts struct {
	dialect string
	tool    string
}

type stmt struct {
	text string
	line int
	end  int
	unit int
}

type unit struct {
	ddl, dml, lock    int
	ddlS, dmlS, lockS string
	timeout, noTx     bool
}

type fileCtx struct {
	file    string
	raw     []string
	o       opts
	created map[string]bool
	units   map[int]*unit
	out     []Finding
}

func newCtx(file, src string, o opts) *fileCtx {
	return &fileCtx{file: file, raw: strings.Split(src, "\n"), o: o, created: map[string]bool{}, units: map[int]*unit{}}
}

func (f *fileCtx) unit(n int) *unit {
	u := f.units[n]
	if u == nil {
		u = &unit{}
		f.units[n] = u
	}
	return u
}

var reIgnore = regexp.MustCompile(`(?i)zdm-ignore(?::\s*([A-Za-z0-9\- ,]+))?`)

// suppressed reports whether a zdm-ignore comment covers the rule between from-1 and to.
func (f *fileCtx) suppressed(rule string, from, to int) bool {
	short := rule[strings.LastIndex(rule, "-")+1:]
	for l := from - 1; l <= to; l++ {
		if l < 1 || l > len(f.raw) {
			continue
		}
		m := reIgnore.FindStringSubmatch(f.raw[l-1])
		if m == nil {
			continue
		}
		if strings.TrimSpace(m[1]) == "" {
			return true
		}
		for _, id := range strings.FieldsFunc(strings.ToUpper(m[1]), func(r rune) bool { return r == ',' || r == ' ' }) {
			if id == strings.ToUpper(short) || id == strings.ToUpper(rule) {
				return true
			}
		}
	}
	return false
}

func clip(s string) string {
	if len(s) > 120 {
		return s[:117] + "..."
	}
	return s
}

func (f *fileCtx) add(rule string, line, end int, text, msg, fix string, tbl, col, obj, typ string) {
	if f.suppressed(rule, line, end) {
		return
	}
	m := metas[rule]
	f.out = append(f.out, Finding{File: f.file, Line: line, Rule: rule, Severity: m.sev, Class: m.class,
		Message: msg, Fix: fix, Statement: clip(text), tbl: tbl, col: col, obj: obj, typ: typ, full: text})
}

var reDollar = regexp.MustCompile(`^\$[A-Za-z_]*\$`)

// splitSQL strips comments, masks literals and splits statements; lines are absolute (base is the first line).
func splitSQL(src string, base int, changesets bool) ([]stmt, map[int]bool) {
	var out []stmt
	noTx := map[int]bool{}
	var cur strings.Builder
	line, start, un := base, 0, 0
	flush := func() {
		t := strings.Join(strings.Fields(cur.String()), " ")
		cur.Reset()
		if t != "" {
			out = append(out, stmt{t, start, line, un})
		}
		start = 0
	}
	put := func(s string) {
		if start == 0 && strings.TrimSpace(s) != "" {
			start = line
		}
		cur.WriteString(s)
	}
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		switch {
		case c == '-' && i+1 < n && src[i+1] == '-':
			j := i
			for j < n && src[j] != '\n' {
				j++
			}
			cm := strings.ToLower(src[i:j])
			if changesets && strings.HasPrefix(cm, "--changeset") {
				flush()
				un++
				if strings.Contains(strings.ReplaceAll(cm, " ", ""), "runintransaction:false") {
					noTx[un] = true
				}
			}
			i = j
		case c == '/' && i+1 < n && src[i+1] == '*':
			j := n
			if k := strings.Index(src[i+2:], "*/"); k >= 0 {
				j = i + 2 + k + 2
			}
			line += strings.Count(src[i:j], "\n")
			put(" ")
			i = j
		case c == '\'':
			j := i + 1
			for j < n {
				if src[j] == '\'' {
					if j+1 < n && src[j+1] == '\'' {
						j += 2
						continue
					}
					break
				}
				j++
			}
			if j < n {
				j++
			}
			put("''")
			line += strings.Count(src[i:j], "\n")
			i = j
		case c == '"' || c == '`':
			j := i + 1
			for j < n && src[j] != c {
				j++
			}
			if j < n {
				j++
			}
			put(src[i:j])
			i = j
		case c == '$':
			if m := reDollar.FindString(src[i:]); m != "" {
				j := n
				if k := strings.Index(src[i+len(m):], m); k >= 0 {
					j = i + len(m) + k + len(m)
				}
				put("''")
				line += strings.Count(src[i:j], "\n")
				i = j
			} else {
				put("$")
				i++
			}
		case c == ';':
			flush()
			i++
		case c == '\n':
			line++
			put(" ")
			i++
		default:
			put(src[i : i+1])
			i++
		}
	}
	flush()
	return out, noTx
}

var (
	reCreateTable = regexp.MustCompile(`(?i)^CREATE (?:UNLOGGED |TEMP(?:ORARY)? )?TABLE (?:IF NOT EXISTS )?(\S+?)\s*(?:\(| AS |$)`)
	reCreateIdx   = regexp.MustCompile(`(?i)^CREATE (?:UNIQUE )?INDEX\b`)
	reIdxName     = regexp.MustCompile(`(?i)^CREATE (?:UNIQUE )?INDEX (?:CONCURRENTLY )?(?:IF NOT EXISTS )?(\S+) ON `)
	reIdxTable    = regexp.MustCompile(`(?i)\bON (?:ONLY )?([^\s(]+)`)
	reAlter       = regexp.MustCompile(`(?i)^ALTER TABLE (?:IF EXISTS )?(?:ONLY )?(\S+) (.*)$`)
	reAddCons     = regexp.MustCompile(`(?i)^ADD (?:CONSTRAINT (\S+) )?(FOREIGN KEY|CHECK|UNIQUE|PRIMARY KEY|EXCLUDE)\b(.*)$`)
	reAddCol      = regexp.MustCompile(`(?i)^ADD (?:COLUMN )?(?:IF NOT EXISTS )?(\S+) (.+)$`)
	reSetNotNull  = regexp.MustCompile(`(?i)^ALTER (?:COLUMN )?(\S+) SET NOT NULL$`)
	reAlterType   = regexp.MustCompile(`(?i)^ALTER (?:COLUMN )?(\S+) (?:SET DATA )?TYPE (.+)$`)
	reModify      = regexp.MustCompile(`(?i)^MODIFY (?:COLUMN )?(\S+) (.+)$`)
	reChange      = regexp.MustCompile(`(?i)^CHANGE (?:COLUMN )?(\S+) (\S+) (.+)$`)
	reRenameCol   = regexp.MustCompile(`(?i)^RENAME (?:COLUMN )?(\S+) TO (\S+)$`)
	reRenameTbl   = regexp.MustCompile(`(?i)^RENAME (?:TO|AS) (\S+)$`)
	reRenameTable = regexp.MustCompile(`(?i)^RENAME TABLE (\S+) TO (\S+)`)
	reDropCol     = regexp.MustCompile(`(?i)^DROP COLUMN (?:IF EXISTS )?(\S+)`)
	reDropTable   = regexp.MustCompile(`(?i)^DROP TABLE (?:IF EXISTS )?([^\s,;]+)`)
	reNotNull     = regexp.MustCompile(`(?i)\bNOT NULL\b`)
	reDefault     = regexp.MustCompile(`(?i)\bDEFAULT\s+(.+?)(?:\s+(?:NOT NULL|NULL|CONSTRAINT|REFERENCES|CHECK|UNIQUE|PRIMARY|COLLATE|GENERATED)\b|$)`)
	reVolatile    = regexp.MustCompile(`(?i)\b(now|current_timestamp|current_date|current_time|localtimestamp|random|gen_random_uuid|uuid_generate_v\d|clock_timestamp|nextval|statement_timestamp|timeofday)\b`)
	reValidate    = regexp.MustCompile(`(?i)\bVALIDATE CONSTRAINT\b`)
	reUpdate      = regexp.MustCompile(`(?i)^UPDATE `)
	reDelete      = regexp.MustCompile(`(?i)^DELETE FROM `)
	reInsertSel   = regexp.MustCompile(`(?i)^INSERT INTO .*\bSELECT\b`)
	reWhere       = regexp.MustCompile(`(?i)\bWHERE\b`)
	reTimeoutPG   = regexp.MustCompile(`(?i)^SET (?:LOCAL |SESSION )?(?:lock_timeout|statement_timeout)\b`)
	reTimeoutMy   = regexp.MustCompile(`(?i)^SET (?:GLOBAL |SESSION )?(?:@@(?:session\.)?)?(?:lock_wait_timeout|innodb_lock_wait_timeout)\b`)
)

func normName(s string) string {
	return strings.ToLower(strings.Trim(strings.TrimSpace(s), "\"`"))
}

func splitTop(s string, sep byte) []string {
	var parts []string
	depth, last := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case sep:
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(s[last:i]))
				last = i + 1
			}
		}
	}
	return append(parts, strings.TrimSpace(s[last:]))
}

func safeDefault(def string, pg bool) bool {
	return !(pg && reVolatile.MatchString(def))
}

// analyze applies R01-R06 per statement and records unit info for R07/R08.
func (f *fileCtx) analyze(stmts []stmt) {
	pg := f.o.dialect == "postgres"
	for _, s := range stmts {
		if m := reCreateTable.FindStringSubmatch(s.text); m != nil {
			f.created[normName(m[1])] = true
		}
	}
	validated := false
	for _, s := range stmts {
		if reValidate.MatchString(s.text) {
			validated = true
		}
	}
	for _, s := range stmts {
		u := f.unit(s.unit)
		t := s.text
		concurrent := strings.Contains(strings.ToUpper(t), "INDEX CONCURRENTLY")
		if u.dml == 0 && (reUpdate.MatchString(t) || reInsertSel.MatchString(t) || (reDelete.MatchString(t) && !reWhere.MatchString(t))) {
			u.dml, u.dmlS = s.line, t
		}
		if reTimeoutPG.MatchString(t) && pg || reTimeoutMy.MatchString(t) && !pg {
			u.timeout = true
		}
		lock := func(tbl string) {
			if !f.created[normName(tbl)] && u.lock == 0 {
				u.lock, u.lockS = s.line, t
			}
		}
		switch {
		case reCreateIdx.MatchString(t):
			tbl := ""
			if m := reIdxTable.FindStringSubmatch(t); m != nil {
				tbl = m[1]
			}
			name := ""
			if m := reIdxName.FindStringSubmatch(t); m != nil {
				name = m[1]
			}
			if pg && !concurrent && !f.created[normName(tbl)] {
				f.add("SK039-R01", s.line, s.end, t, "CREATE INDEX without CONCURRENTLY blocks writes on "+tbl+" while the index builds.",
					"Use CREATE INDEX CONCURRENTLY outside a transaction.", tbl, "", name, "")
				lock(tbl)
			}
		case reRenameTable.MatchString(t):
			m := reRenameTable.FindStringSubmatch(t)
			f.add("SK039-R04", s.line, s.end, t, "RENAME TABLE "+m[1]+" breaks code versions that still use the old name.",
				"Expand/contract: add a view or new table, move the code, drop the old name later.", m[1], "", m[2], "")
			lock(m[1])
		case reDropTable.MatchString(t):
			m := reDropTable.FindStringSubmatch(t)
			if !f.created[normName(m[1])] {
				f.add("SK039-R05", s.line, s.end, t, "DROP TABLE "+m[1]+" is destructive and breaks code that still reads it.",
					"Stop all reads and writes first (contract phase), keep a snapshot, then drop.", m[1], "", "", "")
				lock(m[1])
			}
		case reAlter.MatchString(t):
			m := reAlter.FindStringSubmatch(t)
			tbl := m[1]
			lock(tbl)
			if f.created[normName(tbl)] {
				continue
			}
			for _, a := range splitTop(m[2], ',') {
				f.alterAction(s, tbl, a, pg, validated)
			}
		}
	}
}

func (f *fileCtx) alterAction(s stmt, tbl, a string, pg, validated bool) {
	t := s.text
	switch {
	case reAddCons.MatchString(a):
		m := reAddCons.FindStringSubmatch(a)
		kind := strings.ToUpper(m[2])
		up := strings.ToUpper(a)
		if !pg || strings.Contains(up, "NOT VALID") || strings.Contains(up, "USING INDEX") {
			return
		}
		cols := ""
		if i, j := strings.Index(a, "("), strings.LastIndex(a, ")"); i >= 0 && j > i {
			cols = a[i+1 : j]
		}
		switch kind {
		case "FOREIGN KEY", "CHECK":
			f.add("SK039-R06", s.line, s.end, t, "ADD CONSTRAINT ("+kind+") on "+tbl+" validates every row while holding a lock.",
				"Add it NOT VALID, then run VALIDATE CONSTRAINT in a later step.", tbl, "", m[1], "")
		default:
			f.add("SK039-R06", s.line, s.end, t, "ADD CONSTRAINT ("+kind+") on "+tbl+" builds an index under an exclusive lock.",
				"Build a unique index CONCURRENTLY first, then ADD CONSTRAINT ... USING INDEX.", tbl, cols, m[1], kind)
		}
	case reSetNotNull.MatchString(a):
		m := reSetNotNull.FindStringSubmatch(a)
		if pg && !validated {
			f.add("SK039-R02", s.line, s.end, t, "SET NOT NULL on "+tbl+"."+m[1]+" scans the whole table under an exclusive lock.",
				"Add CHECK (col IS NOT NULL) NOT VALID, VALIDATE it, then SET NOT NULL.", tbl, m[1], "", "")
		}
	case reAlterType.MatchString(a):
		m := reAlterType.FindStringSubmatch(a)
		nt := strings.TrimSpace(strings.Split(m[2], " USING ")[0])
		if pg && !strings.EqualFold(nt, "text") {
			f.add("SK039-R03", s.line, s.end, t, "ALTER COLUMN TYPE on "+tbl+"."+m[1]+" may rewrite the table under an exclusive lock.",
				"Add a new column, backfill in batches, switch the code, drop the old column.", tbl, m[1], "", nt)
		}
	case reModify.MatchString(a) && !pg:
		m := reModify.FindStringSubmatch(a)
		f.add("SK039-R03", s.line, s.end, t, "MODIFY COLUMN on "+tbl+"."+m[1]+" may rebuild the table.",
			"Add a new column, backfill in batches, switch the code, drop the old column.", tbl, m[1], "", m[2])
	case reChange.MatchString(a) && !pg:
		m := reChange.FindStringSubmatch(a)
		f.add("SK039-R03", s.line, s.end, t, "CHANGE COLUMN on "+tbl+"."+m[1]+" may rebuild the table.",
			"Add a new column, backfill in batches, switch the code, drop the old column.", tbl, m[1], "", m[3])
		if normName(m[1]) != normName(m[2]) {
			f.add("SK039-R04", s.line, s.end, t, "CHANGE COLUMN renames "+m[1]+" to "+m[2]+" and breaks older code.",
				"Expand/contract: add the new column, dual-write, drop the old one later.", tbl, m[1], m[2], "")
		}
	case reRenameCol.MatchString(a):
		m := reRenameCol.FindStringSubmatch(a)
		f.add("SK039-R04", s.line, s.end, t, "RENAME COLUMN "+tbl+"."+m[1]+" breaks code versions that still use the old name.",
			"Expand/contract: add the new column, dual-write, drop the old one later.", tbl, m[1], m[2], "")
	case reRenameTbl.MatchString(a):
		m := reRenameTbl.FindStringSubmatch(a)
		f.add("SK039-R04", s.line, s.end, t, "RENAME TO on "+tbl+" breaks code versions that still use the old name.",
			"Expand/contract: add a view or new table, move the code, drop the old name later.", tbl, "", m[1], "")
	case reDropCol.MatchString(a):
		m := reDropCol.FindStringSubmatch(a)
		f.add("SK039-R05", s.line, s.end, t, "DROP COLUMN "+tbl+"."+m[1]+" is destructive and breaks code that still reads it.",
			"Stop all reads and writes first (contract phase), keep a snapshot, then drop.", tbl, m[1], "", "")
	case reAddCol.MatchString(a):
		m := reAddCol.FindStringSubmatch(a)
		switch strings.ToUpper(m[1]) {
		case "INDEX", "KEY", "FULLTEXT", "SPATIAL", "PARTITION", "UNIQUE":
			return
		}
		def := m[2]
		dm := reDefault.FindStringSubmatch(def)
		typ := strings.TrimSpace(reDefault.ReplaceAllString(reNotNull.ReplaceAllString(def, ""), ""))
		if !reNotNull.MatchString(def) {
			return
		}
		if dm == nil {
			f.add("SK039-R02", s.line, s.end, t, "ADD COLUMN "+m[1]+" NOT NULL without a default fails or rewrites "+tbl+".",
				"Add the column nullable, backfill in batches, then enforce NOT NULL.", tbl, m[1], "", typ)
		} else if !safeDefault(dm[1], pg) {
			f.add("SK039-R02", s.line, s.end, t, "ADD COLUMN "+m[1]+" NOT NULL with a volatile default rewrites "+tbl+".",
				"Add the column nullable, backfill in batches, then enforce NOT NULL.", tbl, m[1], "", typ)
		}
	}
}

// finish emits R07 and R08 from the collected unit info.
func (f *fileCtx) finish(noTx map[int]bool, fileNoTx bool) {
	ids := make([]int, 0, len(f.units))
	for id := range f.units {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	pg := f.o.dialect == "postgres"
	for _, id := range ids {
		u := f.units[id]
		nt := fileNoTx || noTx[id] || u.noTx
		if pg && !nt && u.lock > 0 && u.dml > 0 {
			f.add("SK039-R07", u.dml, u.dml, u.dmlS, "DDL and a bulk data change share one transaction; the DDL lock is held for the whole backfill.",
				"Move the backfill to its own non-transactional migration and run it in batches.", "", "", "", "")
		}
		if u.lock > 0 && !u.timeout {
			f.add("SK039-R08", u.lock, u.lock, u.lockS, "Lock-taking DDL runs without lock_timeout or statement_timeout.",
				"Set lock_timeout (and statement_timeout) before the DDL so a blocked lock fails fast.", "", "", "", "")
		}
	}
}

func sortFindings(fs []Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Rule < b.Rule
	})
}
