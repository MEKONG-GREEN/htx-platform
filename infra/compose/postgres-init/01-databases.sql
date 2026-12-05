-- Chạy một lần khi tạo volume Postgres lần đầu.
CREATE EXTENSION IF NOT EXISTS postgis;
CREATE DATABASE htx_test OWNER htx;
\connect htx_test
CREATE EXTENSION IF NOT EXISTS postgis;
