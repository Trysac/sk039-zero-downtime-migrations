# Security and threat model

## Threat model

`zero-downtime-migrations` reads files that may come from untrusted repositories or pipelines.

## Guarantees

1. Input files are parsed as text; their content is never executed.
2. No network access: the module imports no network or process-execution packages.
3. Command-line paths are handled outside the `main` package so gosec can check them (ADR 0002).
4. gosec, semgrep, gitleaks and govulncheck run in the gate on every change.
