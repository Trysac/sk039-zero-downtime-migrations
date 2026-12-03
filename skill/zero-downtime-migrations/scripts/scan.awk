# Statement-level scanner for SK039-R01..R05 (Postgres oriented). Input: one SQL file.
function report(rule, msg) {
  printf "%s:%d: %s %s\n", file, startline, rule, msg
  found = 1
}
function tablename(u,   t) { t = u; sub(/^.* ON (ONLY )?/, "", t); sub(/[ (].*$/, "", t); return t }
function createdname(u,   t) { t = u; sub(/^ ?CREATE (UNLOGGED |TEMP |TEMPORARY )?TABLE (IF NOT EXISTS )?/, "", t); sub(/[ (].*$/, "", t); return t }
function altername(u,   t) { t = u; sub(/^ ?ALTER TABLE (IF EXISTS )?(ONLY )?/, "", t); sub(/ .*$/, "", t); return t }
function droptable(u,   t) { t = u; sub(/^ ?DROP TABLE (IF EXISTS )?/, "", t); sub(/[ ,;].*$/, "", t); return t }
function check(s,    u) {
  gsub(/[ \t\r\n]+/, " ", s)
  u = toupper(s)
  if (u ~ /^ ?CREATE (UNIQUE )?INDEX / && u !~ /INDEX CONCURRENTLY/) {
    if (!(tablename(u) in created)) report("SK039-R01", "CREATE INDEX without CONCURRENTLY blocks writes")
  }
  if (u ~ /^ ?CREATE (UNLOGGED |TEMP |TEMPORARY )?TABLE /) created[createdname(u)] = 1
  if (u ~ /^ ?ALTER TABLE / && !(altername(u) in created)) {
    if (u ~ / ADD (COLUMN )?[A-Z0-9_"]+ [^,]*NOT NULL/ && u !~ / DEFAULT / && u !~ / ADD (CONSTRAINT|CHECK|UNIQUE|PRIMARY|FOREIGN) /)
      report("SK039-R02", "ADD COLUMN NOT NULL without a default")
    if (u ~ / ALTER (COLUMN )?[A-Z0-9_"]+ (SET DATA )?TYPE / && u !~ / TYPE TEXT( |$)/)
      report("SK039-R03", "ALTER COLUMN TYPE may rewrite the table")
    if (u ~ / RENAME / && u !~ / RENAME (CONSTRAINT|INDEX) /)
      report("SK039-R04", "RENAME breaks code that still uses the old name")
    if (u ~ / DROP COLUMN /)
      report("SK039-R05", "DROP COLUMN is destructive")
  }
  if (u ~ /^ ?RENAME TABLE /) report("SK039-R04", "RENAME TABLE breaks code that still uses the old name")
  if (u ~ /^ ?DROP TABLE / && !(droptable(u) in created)) report("SK039-R05", "DROP TABLE is destructive")
}
function ignored(line) { return (line in ignoreall) || ((line - 1) in ignoreall) }
BEGIN { buf = ""; startline = 0; found = 0 }
{
  line = $0
  if (line ~ /zdm-ignore/) ignoreall[NR] = 1
  sub(/--.*$/, "", line)
  gsub(/'[^']*'/, "''", line)
  n = split(line, parts, ";")
  for (i = 1; i <= n; i++) {
    if (parts[i] ~ /[^ \t\r]/ && startline == 0) startline = NR
    buf = buf " " parts[i]
    if (i < n) {
      if (!ignored(startline)) check(buf)
      buf = ""; startline = 0
    }
  }
}
END {
  if (buf ~ /[^ \t\r]/ && !ignored(startline)) check(buf)
  exit found ? 1 : 0
}
