CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS business;

CREATE TABLE IF NOT EXISTS business.businesses (
  id              bigserial PRIMARY KEY,
  name            varchar(255) NOT NULL,
  description     text,
  category        varchar(100) NOT NULL,
  city            varchar(100) NOT NULL,
  state           varchar(100) NOT NULL,
  country         varchar(100) NOT NULL,
  lat             double precision,
  lng             double precision,
  avg_rating      numeric(3,2) NOT NULL DEFAULT 0,
  review_count    integer NOT NULL DEFAULT 0,
  ranking_score   numeric(10,4) NOT NULL DEFAULT 0,
  created_at      timestamp(0) with time zone NOT NULL DEFAULT NOW(),
  updated_at      timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_businesses_category ON business.businesses (category);
CREATE INDEX IF NOT EXISTS idx_businesses_city ON business.businesses (city);
CREATE INDEX IF NOT EXISTS idx_businesses_name_trgm ON business.businesses USING gin (name gin_trgm_ops);

CREATE OR REPLACE FUNCTION business.set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trig_businesses_updated_at ON business.businesses;
CREATE TRIGGER trig_businesses_updated_at
BEFORE UPDATE ON business.businesses
FOR EACH ROW EXECUTE FUNCTION business.set_updated_at();
