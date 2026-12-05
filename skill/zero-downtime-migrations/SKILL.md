---
name: zero-downtime-migrations
description: "Review SQL migration files (Flyway, Liquibase, goose, sqlx) for blocking operations and plan expand/contract changes with no downtime. Works on files only, never on a live database. Use when a pull request adds or changes database migration files."
metadata:
  version: "1.0.0"
---

# Zero-downtime migrations

Review migration files before they run against a database with live traffic.
Work on files only. Never connect to a database, never run a migration.

## When to use

- The user asks to review a migration or to "add a NOT NULL column".
- Files appear in `db/migration`, `migrations/`, or a Liquibase changelog.
- A statement uses `CREATE INDEX` without `CONCURRENTLY`, `ALTER COLUMN TYPE`, `RENAME` or `DROP`.
- A schema change is planned for a system that has active traffic.

## When NOT to use

- Reviewing an EF Core migration: use ef-core-migrations-review.
- Tuning a slow query rather than a schema change: use postgres-explain-review or mysql-explain-tuning.
- Choosing tables, keys and indexes for a new schema: use schema-index-design-review.
- Live lock analysis on a real database: the scanner never connects and cannot know table sizes.
- Ordering the deploy and rollback around the migration: use deploy-plan-rollback.

## Flow

1. Locate the migration files and detect the tool: Flyway (`V1__name.sql`), Liquibase (XML, YAML or formatted SQL), goose (`-- +goose Up`), sqlx (`0001_name.up.sql`).
2. Run the lite scanner on the new files (see "Scripts").
3. Classify every statement as safe, blocking, or destructive using `references/operations.md`.
4. Rewrite each blocking statement as expand, backfill and contract steps (`references/expand-contract.md`).
5. Propose the deploy order of code and schema: expand first, new code second, contract last.
6. Write the rollback of every step.
7. Scan again and hand over the plan.

## Scripts

```sh
sh scripts/scan.sh path/to/V2__change.sql
```

The scanner covers rules R01 to R05 on SQL files with the Postgres dialect. It prints
`file:line: SK039-Rnn message` and exits 1 when it finds something, 0 when clean, 2 on a usage error.
Pass one or more files. It does not read Liquibase XML or YAML; read those by hand with the table below.

## Rules covered

| Rule | Detects | Class |
| --- | --- | --- |
| R01 | `CREATE INDEX` without `CONCURRENTLY` | blocking |
| R02 | `ADD COLUMN ... NOT NULL` without a safe default | blocking |
| R03 | `ALTER COLUMN ... TYPE` (table rewrite) | blocking |
| R04 | `RENAME COLUMN` or `RENAME TO` | breaking |
| R05 | `DROP COLUMN` or `DROP TABLE` | destructive |

Rules R06 to R08 (constraints without `NOT VALID`, DDL plus bulk DML in one transaction, missing timeouts) are in `references/operations.md` for manual review.

## Output

Report each finding as `file:line rule class` followed by a one-line fix. Then give the plan:

1. Expand: additive and safe changes (nullable column, `CONCURRENTLY` index).
2. Backfill: batched updates, small batches, pauses between batches.
3. Contract: drop or rename only after no code version uses the old shape.
4. Rollback note per step.

## Limits

- No database access: it cannot know table size or lock contention. Treat "blocking" as "can block on a large table".
- Dialect rules differ. The scanner assumes Postgres; check MySQL behavior by hand (`references/operations.md`).
- Suppress a reviewed statement with a comment `zdm-ignore: R05` on the line before it.
