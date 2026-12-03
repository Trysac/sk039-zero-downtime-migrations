-- liquibase formatted sql

--changeset ana:1
SET lock_timeout = '5s';
CREATE INDEX idx_users_email ON users (email);
--rollback DROP INDEX idx_users_email;

--changeset ana:2 runInTransaction:false
CREATE INDEX CONCURRENTLY idx_users_name ON users (name);
