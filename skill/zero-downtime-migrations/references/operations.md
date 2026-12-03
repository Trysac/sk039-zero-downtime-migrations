# Dangerous operations

Assume a large table with constant reads and writes.

| Operation | Why it hurts | Safe form |
| --- | --- | --- |
| `CREATE INDEX` (R01) | Blocks writes while the index builds | `CREATE INDEX CONCURRENTLY`, outside a transaction |
| `ADD COLUMN x INT NOT NULL` (R02) | Fails on existing rows or rewrites the table | Add nullable, backfill in batches, then add the constraint |
| `ADD COLUMN x INT DEFAULT 0` | Safe on Postgres 11+ for constant defaults; rewrites on older versions and on volatile defaults such as `now()` or `random()` | Constant default, or nullable plus backfill |
| `ALTER COLUMN TYPE` (R03) | Rewrites the table under an exclusive lock | New column, backfill, switch code, drop the old one |
| `RENAME COLUMN` / `RENAME TO` (R04) | Old code versions fail at once | Add new name, dual-write, drop old name later |
| `DROP COLUMN` / `DROP TABLE` (R05) | Irreversible; old code fails | Contract phase only, after a snapshot |
| `ADD CONSTRAINT` (R06) | Validates every row under a lock | `ADD CONSTRAINT ... NOT VALID`, then `VALIDATE CONSTRAINT` later |
| DDL plus bulk `UPDATE` in one transaction (R07) | Lock is held for the whole backfill | Separate migrations; batch the backfill |
| No `lock_timeout` (R08) | A queued DDL blocks every later query | `SET lock_timeout = '5s'` before DDL (MySQL: `lock_wait_timeout`) |

## MySQL notes

- `CREATE INDEX` is usually online with InnoDB, so R01 is not reported for MySQL.
- `MODIFY` and `CHANGE COLUMN` can rewrite the table: treat like R03.
- DDL commits implicitly; transactions do not protect a half-applied migration.
