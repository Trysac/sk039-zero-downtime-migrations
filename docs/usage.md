# Usage

## Commands

```
zero-downtime-migrations check <path> [--tool auto|flyway|liquibase|goose|sqlx] [--dialect postgres|mysql] [--format json|md]
zero-downtime-migrations plan  <file> [--tool ...] [--dialect ...] [--format json|md]
zero-downtime-migrations --version | --help
```

`<path>` is a file or a directory. Directories are walked in sorted order; `.sql`, `.xml`, `.yaml` and `.yml` files are read.
`plan` needs exactly one file. Flags may come before or after the path, as `--flag value` or `--flag=value`.

## Tool detection

With `--tool auto`: `V1__x.sql` / `R__x.sql` is Flyway; `U1__x.sql` is a Flyway undo script and is skipped;
`0001_x.up.sql` is sqlx (`.down.sql` is skipped); a file with `-- +goose` markers is goose; XML and YAML files,
and SQL containing `-- liquibase formatted sql`, are Liquibase. Files under `db/migration` are Flyway. Other SQL is `generic`.
The goose Down section is never analyzed.

## Dialects

`postgres` (default) reports R01, R06 and R07. `mysql` reports `MODIFY` and `CHANGE` as R03 and expects `lock_wait_timeout` for R08.

## Exit codes

0 no findings, 1 findings, 2 usage or input error (bad flag, missing or unreadable file).

## JSON schema (`check`)

```json
{
  "tool": "flyway",
  "dialect": "postgres",
  "files": [{"path": "db/migration/V2__add_index.sql", "tool": "flyway"}],
  "findings": [
    {"file": "db/migration/V2__add_index.sql", "line": 2, "rule": "SK039-R01",
     "severity": "error", "class": "blocking", "message": "...", "fix": "...", "statement": "..."}
  ]
}
```

Findings are sorted by file, line, rule. Paths are relative with `/`. `severity` is `error` or `warning`;
`class` is `blocking`, `breaking`, `destructive` or `risky`.

## JSON schema (`plan`)

Keys: `file`, `tool`, `dialect`, `phases` (always `expand`, `backfill`, `contract`, each with `steps` holding
`rule`, `line`, `action`, `sql`, `rollback`), `deploy_order`, `rollback` and `tool_notes`.
The same input always gives the same bytes.

## Related repositories

u076-sql-migration-lint (Python) and u285-migration-runner are related, but do not plan expand/contract or cover
Liquibase and sqlx. Also related to sk038 and sk040.
