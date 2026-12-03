package main

import (
	"regexp"
	"strings"
)

type step struct {
	Rule     string `json:"rule"`
	Line     int    `json:"line"`
	Action   string `json:"action"`
	SQL      string `json:"sql"`
	Rollback string `json:"rollback"`
}

type phase struct {
	Name  string `json:"name"`
	Steps []step `json:"steps"`
}

type Plan struct {
	File        string   `json:"file"`
	Tool        string   `json:"tool"`
	Dialect     string   `json:"dialect"`
	Phases      []phase  `json:"phases"`
	DeployOrder []string `json:"deploy_order"`
	Rollback    []string `json:"rollback"`
	ToolNotes   []string `json:"tool_notes"`
}

func orv(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

var reCreateIdxWord = regexp.MustCompile(`(?i)^(CREATE (?:UNIQUE )?INDEX) `)

var toolNotes = map[string]string{
	"flyway":    "Flyway: run CONCURRENTLY statements in a migration with executeInTransaction=false (script config file).",
	"liquibase": "Liquibase: put CONCURRENTLY statements in a sql change of a changeSet with runInTransaction=\"false\".",
	"goose":     "goose: start the migration with -- +goose NO TRANSACTION for CONCURRENTLY statements.",
	"sqlx":      "sqlx: add -- no-transaction on the first line of the migration for CONCURRENTLY statements.",
	"generic":   "Run CONCURRENTLY statements outside a transaction.",
}

func batch(tbl, col, val string) string {
	return "UPDATE " + tbl + " SET " + col + " = " + val + " WHERE <key> BETWEEN <lo> AND <hi> AND " + col + " IS NULL;  -- repeat per batch of 1000-10000 rows, pause between batches"
}

// buildPlan derives the expand/backfill/contract plan from findings. Same input, same output.
func buildPlan(file, tool, dialect string, fs []Finding) Plan {
	p := Plan{File: file, Tool: tool, Dialect: dialect}
	ph := map[string][]step{}
	for _, fd := range fs {
		t, c := orv(fd.tbl, "<table>"), orv(fd.col, "<column>")
		add := func(name, action, sql, rb string) {
			ph[name] = append(ph[name], step{fd.Rule, fd.Line, action, sql, rb})
		}
		switch fd.Rule {
		case "SK039-R01":
			sql := reCreateIdxWord.ReplaceAllString(fd.full, "$1 CONCURRENTLY ")
			if !strings.Contains(sql, "CONCURRENTLY") {
				sql = "CREATE INDEX CONCURRENTLY " + orv(fd.obj, "<index>") + " ON " + t + " (<columns>);"
			}
			add("expand", "Build the index without blocking writes (outside a transaction).", sql+";", "DROP INDEX CONCURRENTLY IF EXISTS "+orv(fd.obj, "<index>")+";")
		case "SK039-R02":
			if fd.typ != "" {
				add("expand", "Add the column as nullable.", "ALTER TABLE "+t+" ADD COLUMN "+c+" "+orv(fd.typ, "<type>")+";", "ALTER TABLE "+t+" DROP COLUMN "+c+";")
				add("backfill", "Fill existing rows in small batches.", batch(t, c, "<value>"), "No rollback needed; rerun is idempotent.")
			}
			cn := strings.ToLower(strings.ReplaceAll(t, ".", "_")) + "_" + strings.ToLower(c) + "_nn"
			if dialect == "mysql" {
				add("contract", "Enforce NOT NULL online.", "ALTER TABLE "+t+" MODIFY "+c+" "+orv(fd.typ, "<type>")+" NOT NULL, ALGORITHM=INPLACE, LOCK=NONE;", "ALTER TABLE "+t+" MODIFY "+c+" "+orv(fd.typ, "<type>")+" NULL;")
			} else {
				add("contract", "Enforce NOT NULL without a long lock.",
					"ALTER TABLE "+t+" ADD CONSTRAINT "+cn+" CHECK ("+c+" IS NOT NULL) NOT VALID; ALTER TABLE "+t+" VALIDATE CONSTRAINT "+cn+"; ALTER TABLE "+t+" ALTER COLUMN "+c+" SET NOT NULL; ALTER TABLE "+t+" DROP CONSTRAINT "+cn+";",
					"ALTER TABLE "+t+" ALTER COLUMN "+c+" DROP NOT NULL;")
			}
		case "SK039-R03":
			nt := orv(fd.typ, "<new type>")
			add("expand", "Add a new column with the new type.", "ALTER TABLE "+t+" ADD COLUMN "+c+"_new "+nt+";", "ALTER TABLE "+t+" DROP COLUMN "+c+"_new;")
			add("backfill", "Copy values in small batches while the code dual-writes.", batch(t, c+"_new", c), "No rollback needed; rerun is idempotent.")
			add("contract", "After the code reads only the new column, swap the names.", "ALTER TABLE "+t+" DROP COLUMN "+c+"; ALTER TABLE "+t+" RENAME COLUMN "+c+"_new TO "+c+";", "Restore the old column from the snapshot taken before this step.")
		case "SK039-R04":
			if fd.col != "" {
				add("expand", "Add the new column next to the old one.", "ALTER TABLE "+t+" ADD COLUMN "+orv(fd.obj, "<new>")+" <type of "+c+">;", "ALTER TABLE "+t+" DROP COLUMN "+orv(fd.obj, "<new>")+";")
				add("backfill", "Copy values in small batches while the code dual-writes.", batch(t, orv(fd.obj, "<new>"), c), "No rollback needed; rerun is idempotent.")
				add("contract", "After the code reads only the new column, drop the old one.", "ALTER TABLE "+t+" DROP COLUMN "+c+";", "Re-add the old column and copy back from the new one.")
			} else {
				nn := orv(fd.obj, "<new name>")
				add("expand", "Expose the new name through an updatable view.", "CREATE VIEW "+nn+" AS SELECT * FROM "+t+";", "DROP VIEW IF EXISTS "+nn+";")
				add("contract", "After all code uses the new name, swap in one short transaction.", "BEGIN; DROP VIEW "+nn+"; ALTER TABLE "+t+" RENAME TO "+nn+"; COMMIT;", "ALTER TABLE "+nn+" RENAME TO "+t+";")
			}
		case "SK039-R05":
			what := "TABLE " + t
			if fd.col != "" {
				what = "COLUMN " + c
			}
			add("contract", "Drop only after no deployed code reads or writes it; snapshot first.", "DROP "+what+";", "Restore from the snapshot taken before the drop (irreversible otherwise).")
		case "SK039-R06":
			if fd.typ == "" {
				add("expand", "Add the constraint without validating existing rows.", strings.TrimSuffix(fd.full, ";")+" NOT VALID;", "ALTER TABLE "+t+" DROP CONSTRAINT "+orv(fd.obj, "<name>")+";")
				add("backfill", "Fix rows that violate the constraint.", "-- find violations with a SELECT, correct them in batches", "No rollback needed.")
				add("contract", "Validate the constraint (weaker lock).", "ALTER TABLE "+t+" VALIDATE CONSTRAINT "+orv(fd.obj, "<name>")+";", "ALTER TABLE "+t+" DROP CONSTRAINT "+orv(fd.obj, "<name>")+";")
			} else {
				ix := strings.ToLower(strings.ReplaceAll(t, ".", "_")) + "_uidx"
				add("expand", "Build the unique index without blocking writes.", "CREATE UNIQUE INDEX CONCURRENTLY "+ix+" ON "+t+" ("+orv(fd.col, "<columns>")+");", "DROP INDEX CONCURRENTLY IF EXISTS "+ix+";")
				add("contract", "Attach the constraint to the existing index.", "ALTER TABLE "+t+" ADD CONSTRAINT "+orv(fd.obj, ix)+" "+fd.typ+" USING INDEX "+ix+";", "ALTER TABLE "+t+" DROP CONSTRAINT "+orv(fd.obj, ix)+";")
			}
		case "SK039-R07":
			add("expand", "Keep the schema change in its own short migration.", "-- migration A: only the DDL", "Revert the DDL with its inverse statement.")
			add("backfill", "Run the data change as a separate non-transactional batched job.", batch("<table>", "<column>", "<value>"), "No rollback needed; rerun is idempotent.")
		case "SK039-R08":
			sql := "SET lock_timeout = '5s'; SET statement_timeout = '60s';"
			if dialect == "mysql" {
				sql = "SET SESSION lock_wait_timeout = 5;"
			}
			add("expand", "Fail fast when the lock cannot be taken; retry the migration.", sql, "Not applicable; the statements only affect the session.")
		}
	}
	for _, n := range []string{"expand", "backfill", "contract"} {
		s := ph[n]
		if s == nil {
			s = []step{}
		}
		p.Phases = append(p.Phases, phase{n, s})
	}
	p.DeployOrder = []string{"Apply nothing blocking: the migration can run as is."}
	p.Rollback = []string{}
	if len(fs) > 0 {
		p.DeployOrder = []string{
			"1. Apply the expand migration (additive, compatible with the running code).",
			"2. Deploy code that writes old and new schema and still reads the old one.",
			"3. Run the backfill in batches and verify the row counts.",
			"4. Deploy code that reads only the new schema.",
			"5. After a soak period, apply the contract migration.",
		}
		for i := len(p.Phases) - 1; i >= 0; i-- {
			for j := len(p.Phases[i].Steps) - 1; j >= 0; j-- {
				s := p.Phases[i].Steps[j]
				p.Rollback = append(p.Rollback, p.Phases[i].Name+" "+s.Rule+" line "+itoa(s.Line)+": "+s.Rollback)
			}
		}
		p.ToolNotes = []string{toolNotes[tool]}
		if p.ToolNotes[0] == "" {
			p.ToolNotes[0] = toolNotes["generic"]
		}
	} else {
		p.ToolNotes = []string{}
	}
	return p
}
