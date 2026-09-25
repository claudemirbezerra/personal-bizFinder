CREATE EXTENSION IF NOT EXISTS citext;

CREATE SCHEMA IF NOT EXISTS auth;

CREATE TABLE IF NOT EXISTS auth.users (
  id bigserial PRIMARY KEY,
  email citext NOT NULL UNIQUE,
  password_hash text NOT NULL,
  created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);
