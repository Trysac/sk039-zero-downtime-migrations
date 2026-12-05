# Architecture

## Overview

`zero-downtime-migrations` (`sk039`) is a zero-dependency Go command-line tool. Review SQL migration files for operations that block or break a live database, and plan expand, backfill and contract steps. Works on files only. No database connection, no network.

## Components

| Path | Role |
|---|---|
| `cmd/zero-downtime-migrations/` | Thin `main` package for the `zero-downtime-migrations` binary: passes `os.Args` to the CLI and exits with its code. |
| `*.go` (root) | Package `zdm`: `liquibase.go`, `plan.go`, `render.go`, `scan.go`, `zdm.go`. |
| `testdata/` | Fixtures for unit and end-to-end tests. |
| `skill/` | Agent skill (`SKILL.md` and helper scripts) that wraps the CLI. |

Rules are identified as `SK039-Rnn`; [rules.md](rules.md) lists them and [usage.md](usage.md) shows
the commands, flags and exit codes.
