package main

import (
	"html"
	"regexp"
	"strings"
)

type lbOp struct {
	name string
	line int
	text string
}

type changeSet struct {
	noTx bool
	ops  []lbOp
	sql  []stmt
}

var lbOps = []string{"createTable", "createIndex", "addColumn", "modifyDataType", "renameColumn", "renameTable",
	"dropColumn", "dropTable", "addNotNullConstraint", "addForeignKeyConstraint", "addUniqueConstraint", "addPrimaryKey", "update"}

var (
	reXMLCS      = regexp.MustCompile(`(?s)<changeSet\b[^>]*>.*?</changeSet>`)
	reXMLOpen    = regexp.MustCompile(`(?s)^<changeSet\b[^>]*>`)
	reXMLBlank   = regexp.MustCompile(`(?s)<!--.*?-->|<rollback\b.*?</rollback>`)
	reXMLSQL     = regexp.MustCompile(`(?s)<sql\b[^>]*>(.*?)</sql>`)
	reNoTxAttr   = regexp.MustCompile(`(?i)runInTransaction\s*[=:]\s*["']?false`)
	reYAMLCS     = regexp.MustCompile(`^\s*-\s*changeSet:`)
	reYAMLOp     = regexp.MustCompile(`^(\s*(?:-\s*)?)(createTable|createIndex|addColumn|modifyDataType|renameColumn|renameTable|dropColumn|dropTable|addNotNullConstraint|addForeignKeyConstraint|addUniqueConstraint|addPrimaryKey|update|sql):\s*(.*)$`)
	reYAMLSQLEnd = regexp.MustCompile(`^\s*(splitStatements|stripComments|endDelimiter|dbms|comment):`)
	reNullFalse  = regexp.MustCompile(`(?i)nullable\s*[=:]\s*["']?false`)
	reDefaultAt  = regexp.MustCompile(`(?i)defaultValue\w*\s*[=:]`)
	reValidFalse = regexp.MustCompile(`(?i)\bvalidate\s*[=:]\s*["']?false`)
	reCDATA      = regexp.MustCompile(`<!\[CDATA\[|\]\]>`)
)

func blankKeep(s string) string {
	return reXMLBlank.ReplaceAllStringFunc(s, func(m string) string {
		b := []byte(m)
		for i, c := range b {
			if c != 0x0a {
				b[i] = ' '
			}
		}
		return string(b)
	})
}

func lineAt(s string, off int) int { return strings.Count(s[:off], "\n") + 1 }

func attr(text, name string) string {
	re := regexp.MustCompile(`(?i)\b` + name + `\s*[=:]\s*["']?([^"'\s,>/]+)`)
	if m := re.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

func parseXML(src string) []changeSet {
	clean := blankKeep(src)
	var res []changeSet
	for _, loc := range reXMLCS.FindAllStringIndex(clean, -1) {
		block := clean[loc[0]:loc[1]]
		cs := changeSet{noTx: reNoTxAttr.MatchString(reXMLOpen.FindString(block))}
		for _, op := range lbOps {
			re := regexp.MustCompile(`(?s)<` + op + `\b(?:[^>]*/>|[^>]*>.*?</` + op + `>)`)
			for _, l := range re.FindAllStringIndex(block, -1) {
				cs.ops = append(cs.ops, lbOp{op, lineAt(clean, loc[0]+l[0]), block[l[0]:l[1]]})
			}
		}
		for _, l := range reXMLSQL.FindAllStringSubmatchIndex(block, -1) {
			body := block[l[2]:l[3]]
			body = html.UnescapeString(reCDATA.ReplaceAllStringFunc(body, func(m string) string { return strings.Repeat(" ", len(m)) }))
			st, _ := splitSQL(body, lineAt(clean, loc[0]+l[2]), false)
			cs.sql = append(cs.sql, st...)
		}
		res = append(res, cs)
	}
	return res
}

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }

func parseYAML(src string) []changeSet {
	lines := strings.Split(src, "\n")
	var res []changeSet
	var cur *changeSet
	for i := 0; i < len(lines); i++ {
		ln := lines[i]
		if reYAMLCS.MatchString(ln) {
			res = append(res, changeSet{})
			cur = &res[len(res)-1]
			continue
		}
		if cur == nil {
			continue
		}
		if reNoTxAttr.MatchString(ln) {
			cur.noTx = true
		}
		m := reYAMLOp.FindStringSubmatch(ln)
		if m == nil {
			continue
		}
		keyCol := len(m[1])
		j := i + 1
		for j < len(lines) && (strings.TrimSpace(lines[j]) == "" || indentOf(lines[j]) > keyCol) {
			j++
		}
		block := strings.Join(lines[i:j], "\n")
		if m[2] == "sql" {
			body := strings.TrimSpace(m[3])
			rest := lines[i+1 : j]
			if body == "" || body == "|" || body == ">" || body == "|-" || body == ">-" {
				for k, r := range rest {
					if sm := regexp.MustCompile(`^\s*sql:\s*(.*)$`).FindStringSubmatch(r); sm != nil {
						cur.sql = append(cur.sql, yamlSQL(sm[1], rest[k+1:], i+k+2)...)
						break
					}
				}
			} else {
				cur.sql = append(cur.sql, yamlSQL(body, rest, i+1)...)
			}
		} else {
			cur.ops = append(cur.ops, lbOp{m[2], i + 1, block})
		}
		i = j - 1
	}
	return res
}

func yamlSQL(first string, rest []string, firstLine int) []stmt {
	var b strings.Builder
	f := strings.TrimSpace(first)
	if f != "" && f != "|" && f != ">" && f != "|-" && f != ">-" {
		b.WriteString(strings.Trim(f, `"`))
	}
	b.WriteString("\n")
	for _, r := range rest {
		if reYAMLSQLEnd.MatchString(r) {
			break
		}
		b.WriteString(r)
		b.WriteString("\n")
	}
	st, _ := splitSQL(b.String(), firstLine, false)
	return st
}

// analyzeLB runs the Liquibase rules for the parsed change sets.
func (f *fileCtx) analyzeLB(sets []changeSet) {
	pg := f.o.dialect == "postgres"
	for _, cs := range sets {
		for _, op := range cs.ops {
			if op.name == "createTable" {
				f.created[normName(attr(op.text, "tableName"))] = true
			}
		}
		for _, s := range cs.sql {
			if m := reCreateTable.FindStringSubmatch(s.text); m != nil {
				f.created[normName(m[1])] = true
			}
		}
	}
	noTx := map[int]bool{}
	for idx, cs := range sets {
		id := idx + 1
		u := f.unit(id)
		noTx[id] = cs.noTx
		st := make([]stmt, len(cs.sql))
		for i, s := range cs.sql {
			s.unit = id
			st[i] = s
		}
		f.analyze(st)
		for _, op := range cs.ops {
			tbl := attr(op.text, "tableName")
			skip := f.created[normName(tbl)]
			lock := func() {
				if !skip && u.lock == 0 {
					u.lock, u.lockS = op.line, "<"+op.name+" "+tbl+">"
				}
			}
			end := op.line + strings.Count(op.text, "\n")
			full := "<" + op.name + " tableName=" + tbl + ">"
			switch op.name {
			case "update":
				if u.dml == 0 {
					u.dml, u.dmlS = op.line, full
				}
			case "createIndex":
				if pg && !skip {
					f.add("SK039-R01", op.line, end, full, "createIndex builds the index without CONCURRENTLY and blocks writes on "+tbl+".",
						"Use a sql change with CREATE INDEX CONCURRENTLY and runInTransaction false.", tbl, "", attr(op.text, "indexName"), "")
				}
				lock()
			case "addColumn":
				lock()
				if !skip && reNullFalse.MatchString(op.text) {
					if !reDefaultAt.MatchString(op.text) {
						f.add("SK039-R02", op.line, end, full, "addColumn with nullable=false and no default fails or rewrites "+tbl+".",
							"Add the column nullable, backfill in batches, then add the NOT NULL constraint.", tbl, attr(op.text, "name"), "", attr(op.text, "type"))
					} else if m := regexp.MustCompile(`(?i)defaultValueComputed\s*[=:]\s*["']?([^"'>]+)`).FindStringSubmatch(op.text); m != nil && !safeDefault(m[1], pg) {
						f.add("SK039-R02", op.line, end, full, "addColumn with a volatile computed default rewrites "+tbl+".",
							"Add the column nullable, backfill in batches, then add the NOT NULL constraint.", tbl, attr(op.text, "name"), "", attr(op.text, "type"))
					}
				}
			case "addNotNullConstraint":
				lock()
				if pg && !skip {
					f.add("SK039-R02", op.line, end, full, "addNotNullConstraint on "+tbl+" scans the table under an exclusive lock.",
						"Add a validated CHECK (col IS NOT NULL) first, then the constraint.", tbl, attr(op.text, "columnName"), "", "")
				}
			case "modifyDataType":
				lock()
				if !skip {
					f.add("SK039-R03", op.line, end, full, "modifyDataType on "+tbl+" may rewrite the table under an exclusive lock.",
						"Add a new column, backfill in batches, switch the code, drop the old column.", tbl, attr(op.text, "columnName"), "", attr(op.text, "newDataType"))
				}
			case "renameColumn":
				lock()
				f.add("SK039-R04", op.line, end, full, "renameColumn on "+tbl+" breaks code versions that still use the old name.",
					"Expand/contract: add the new column, dual-write, drop the old one later.", tbl, attr(op.text, "oldColumnName"), attr(op.text, "newColumnName"), "")
			case "renameTable":
				ot := attr(op.text, "oldTableName")
				u.lock, u.lockS = firstNonZero(u.lock, op.line), full
				f.add("SK039-R04", op.line, end, "<renameTable "+ot+">", "renameTable breaks code versions that still use the old name.",
					"Expand/contract: add a view or new table, move the code, drop the old name later.", ot, "", attr(op.text, "newTableName"), "")
			case "dropColumn":
				lock()
				f.add("SK039-R05", op.line, end, full, "dropColumn on "+tbl+" is destructive and breaks code that still reads it.",
					"Stop all reads and writes first (contract phase), keep a snapshot, then drop.", tbl, attr(op.text, "columnName"), "", "")
			case "dropTable":
				lock()
				f.add("SK039-R05", op.line, end, full, "dropTable on "+tbl+" is destructive and breaks code that still reads it.",
					"Stop all reads and writes first (contract phase), keep a snapshot, then drop.", tbl, "", "", "")
			case "addForeignKeyConstraint":
				tbl = attr(op.text, "baseTableName")
				if pg && !reValidFalse.MatchString(op.text) && !f.created[normName(tbl)] {
					f.add("SK039-R06", op.line, end, "<addForeignKeyConstraint "+tbl+">", "addForeignKeyConstraint validates every row of "+tbl+" while holding a lock.",
						"Set validate=false (NOT VALID) and validate in a later step.", tbl, "", attr(op.text, "constraintName"), "")
				}
				if !f.created[normName(tbl)] && u.lock == 0 {
					u.lock, u.lockS = op.line, "<addForeignKeyConstraint "+tbl+">"
				}
			case "addUniqueConstraint", "addPrimaryKey":
				lock()
				if pg && !skip {
					f.add("SK039-R06", op.line, end, full, op.name+" on "+tbl+" builds an index under an exclusive lock.",
						"Build a unique index CONCURRENTLY first, then add the constraint using that index.", tbl, attr(op.text, "columnNames"), attr(op.text, "constraintName"), "UNIQUE")
				}
			}
		}
	}
	f.finish(noTx, false)
}

func firstNonZero(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}
