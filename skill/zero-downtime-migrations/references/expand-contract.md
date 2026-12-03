# Expand, backfill, contract

Three phases, each deployed on its own. Old and new code must both work between phases.

1. Expand: add the new column, table or index in a way that never blocks. No code depends on it yet.
2. Backfill: copy data in batches of 1000 to 10000 rows with a pause between batches. Make it idempotent (`WHERE new_col IS NULL`).
3. Contract: after every code version uses only the new shape, drop the old one.

## Deploy order

1. Run the expand migration.
2. Deploy code that writes both shapes and reads the new one.
3. Run the backfill.
4. Deploy code that uses only the new shape.
5. Run the contract migration.

## Example: change a column type

```sql
-- expand
ALTER TABLE accounts ADD COLUMN balance_new numeric(20,4);
-- backfill (repeat per batch)
UPDATE accounts SET balance_new = balance WHERE id BETWEEN :lo AND :hi AND balance_new IS NULL;
-- contract
ALTER TABLE accounts DROP COLUMN balance;
ALTER TABLE accounts RENAME COLUMN balance_new TO balance;
```

## Rollback

- Expand: drop what was added.
- Backfill: nothing to undo; rerun is safe.
- Contract: restore from the snapshot taken before the drop. Take it first.
