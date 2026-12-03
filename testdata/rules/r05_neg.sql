SET lock_timeout = '5s';
-- zdm-ignore: R05 contract phase done, code no longer reads the column
ALTER TABLE users DROP COLUMN legacy_flag;
