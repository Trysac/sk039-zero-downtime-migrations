SET lock_timeout = '5s';
ALTER TABLE users RENAME CONSTRAINT users_pk TO members_pk;
