SET lock_timeout = '5s';
ALTER TABLE users RENAME COLUMN fullname TO full_name;
ALTER TABLE users RENAME TO members;
