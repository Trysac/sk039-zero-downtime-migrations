# 2. Standard gate program

- Status: accepted
- Date: 2026-12-05

## Context

The repository had no CI. The portfolio's central CI runs `go run ./scripts/check`, which needs
the gate program, its semgrep and gitleaks configuration and the documentation manifest. gosec
(G703) treats `os.Args` as a taint source and accepts only `filepath.Base`/`Rel` as sanitizers,
so a path read from the command line inside `main` is reported even after `filepath.Clean`.

## Decision

Adopt the factory gate program unchanged (format, vet, gosec, semgrep, tests with >= 80 % total
coverage, docs, gitleaks, govulncheck). Keep every `main` package a one-line call into a
non-`main` package that parses arguments, so taint analysis does not flag the user-chosen paths a
CLI is meant to read. Never use `#nosec` to silence the gate.

## Consequences

- CI and local runs share one definition of done.
- Behavior lives in testable packages; the gate cannot be silenced from the code.
