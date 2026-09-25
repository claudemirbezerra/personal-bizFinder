CREATE SCHEMA IF NOT EXISTS review;

CREATE TABLE IF NOT EXISTS review.reviews (
  id bigserial PRIMARY KEY,
  user_id bigint NOT NULL REFERENCES auth.users (id) ON DELETE RESTRICT,
  business_id bigint NOT NULL REFERENCES business.businesses (id) ON DELETE RESTRICT,
  rating smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
  comment text,
  created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
  updated_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
  CONSTRAINT reviews_user_id_business_id_key UNIQUE (user_id, business_id)
);

CREATE INDEX IF NOT EXISTS idx_reviews_business_id ON review.reviews (business_id);

CREATE OR REPLACE FUNCTION review.set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trig_reviews_updated_at ON review.reviews;
CREATE TRIGGER trig_reviews_updated_at
BEFORE UPDATE ON review.reviews
FOR EACH ROW EXECUTE FUNCTION review.set_updated_at();
