# zero-downtime-migrations

Review SQL migration files for operations that block or break a live database, and plan
expand, backfill and contract steps. Works on files only. No database connection, no network.

Supports Flyway, Liquibase (XML, YAML, formatted SQL), goose and sqlx, with Postgres and MySQL dialects.
Go, standard library only.

## Install

```sh
go build -o zero-downtime-migrations ./cmd/zero-downtime-migrations
```

## Use it in an agent

To use it in an agent, copy the folder `skill/zero-downtime-migrations/` to where it looks for skills (Claude Code: `~/.claude/skills/`), start a new session and ask for the task ("Is this migration safe to run without downtime?") or call `/zero-downtime-migrations`.

## Usage

```sh
zero-downtime-migrations check db/migration
zero-downtime-migrations check migrations --tool goose --dialect mysql --format json
zero-downtime-migrations plan db/migration/V3__change_type.sql
```

Flags: `--tool auto|flyway|liquibase|goose|sqlx`, `--dialect postgres|mysql`, `--format json|md`
(default `md`), `--version`, `--help`.

## Example output

```
# zero-downtime-migrations report

Tool: generic | Dialect: postgres | Files: 1 | Findings: 1

## r03_pos.sql

- line 2 SK039-R03 [blocking] ALTER COLUMN TYPE on accounts.balance may rewrite the table under an exclusive lock.
  Fix: Add a new column, backfill in batches, switch the code, drop the old column.
```

## Rules

| Id | Detects |
| --- | --- |
| SK039-R01 | `CREATE INDEX` without `CONCURRENTLY` (Postgres) |
| SK039-R02 | `ADD COLUMN ... NOT NULL` without a safe default |
| SK039-R03 | `ALTER COLUMN TYPE` or MySQL `MODIFY` that rewrites the table |
| SK039-R04 | `RENAME COLUMN` or `RENAME TABLE` |
| SK039-R05 | `DROP COLUMN` or `DROP TABLE` |
| SK039-R06 | `ADD CONSTRAINT` without `NOT VALID` (Postgres) |
| SK039-R07 | DDL and bulk DML in one transaction (Postgres) |
| SK039-R08 | Missing `lock_timeout` or `statement_timeout` |

Suppress one reviewed statement with a comment `zdm-ignore: R05` on the line before it.

## Exit codes

`0` no findings, `1` findings, `2` usage or input error. Output is deterministic.

## More

- `docs/usage.md` CLI reference and JSON schema
- `docs/rules.md` every rule with examples
- `docs/process-log.md` development record
- `skill/zero-downtime-migrations/` agent skill that runs without compiling the CLI (`sh scripts/scan.sh file.sql`)
- Tests: `sh scripts/check.sh`
