# Migration tools

| Tool | File shape | Notes |
| --- | --- | --- |
| Flyway | `V1__name.sql`, `R__name.sql`, `U1__name.sql` | `U` files are undo scripts; skip them. Disable the transaction for `CONCURRENTLY` with `executeInTransaction=false` in the script config. |
| Liquibase | XML, YAML or formatted SQL changelog | One `changeSet` is one unit. Use `runInTransaction="false"` for `CONCURRENTLY`. Read `rollback` blocks separately. |
| goose | `-- +goose Up` and `-- +goose Down` in one file | Review only the Up section. Use `-- +goose NO TRANSACTION` for `CONCURRENTLY`. |
| sqlx | `0001_name.up.sql` and `0001_name.down.sql` | Review `.up.sql`. A first line `-- no-transaction` disables the transaction. |
