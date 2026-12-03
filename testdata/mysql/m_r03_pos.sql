SET SESSION lock_wait_timeout = 5;
ALTER TABLE accounts MODIFY COLUMN balance DECIMAL(20,4) NOT NULL;
