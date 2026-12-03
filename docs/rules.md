# Rules

All findings are errors unless noted. Suppress with a comment `zdm-ignore: R05` on the line before a statement.

## SK039-R01 CREATE INDEX without CONCURRENTLY

Severity error, class blocking, Postgres only. A plain index build blocks writes on the table.
Not reported for a table created in the same file.

Positive: `CREATE INDEX idx_orders_customer ON orders (customer_id);`
Negative: `CREATE INDEX CONCURRENTLY idx_orders_customer ON orders (customer_id);`
Fix: use `CONCURRENTLY` and run outside a transaction.

## SK039-R02 ADD COLUMN NOT NULL without a safe default

Severity error, class blocking. Fails on existing rows or rewrites the table. Volatile defaults (`now()`, `random()`)
and `SET NOT NULL` on an existing column are reported too.

Positive: `ALTER TABLE users ADD COLUMN age INT NOT NULL;`
Negative: `ALTER TABLE users ADD COLUMN active BOOLEAN NOT NULL DEFAULT false;`
Fix: add nullable, backfill in batches, then add the constraint.

## SK039-R03 ALTER COLUMN TYPE

Severity error, class blocking. Postgres `ALTER COLUMN ... TYPE`, MySQL `MODIFY` and `CHANGE`.
Positive: `ALTER TABLE accounts ALTER COLUMN balance TYPE numeric(20,4);`
Fix: new column, backfill, switch code, drop the old column.

## SK039-R04 RENAME COLUMN or TABLE

Severity error, class breaking. Old code versions still use the old name.
Positive: `ALTER TABLE users RENAME COLUMN name TO full_name;`
Fix: expand/contract with dual writes.

## SK039-R05 DROP COLUMN or TABLE

Severity error, class destructive. Irreversible and breaks code that still reads it.
Positive: `ALTER TABLE users DROP COLUMN legacy;`
Negative: a statement marked `zdm-ignore: R05` after the contract phase.
Fix: drop only in the contract phase, after a snapshot.

## SK039-R06 ADD CONSTRAINT without NOT VALID

Severity error, class blocking, Postgres only. Validates every row while holding a lock. Foreign keys, checks,
unique and primary keys are covered.
Positive: `ALTER TABLE orders ADD CONSTRAINT fk FOREIGN KEY (c) REFERENCES customers (id);`
Negative: the same with `NOT VALID`, then `VALIDATE CONSTRAINT` in a later migration.

## SK039-R07 DDL and bulk DML in one transaction

Severity warning, class risky, Postgres only. A lock-taking DDL followed by an `UPDATE` or `DELETE` keeps the lock
for the whole backfill. Not reported when the transaction is disabled (`-- +goose NO TRANSACTION`, `runInTransaction="false"`).
Fix: split into separate migrations and batch the backfill.

## SK039-R08 Missing lock_timeout or statement_timeout

Severity warning, class risky. A DDL that waits for a lock queues every later query behind it. MySQL: `lock_wait_timeout`.
Positive: an `ALTER TABLE` with no `SET lock_timeout` before it.
Negative: `SET lock_timeout = '5s';` first.
