SET lock_timeout = '5s';
ALTER TABLE accounts ALTER COLUMN balance TYPE numeric(20,4);
