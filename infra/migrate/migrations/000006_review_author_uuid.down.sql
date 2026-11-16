-- Old authors are not recreated. UUID reviews are deleted before the column returns to bigint.
CREATE TABLE auth.users (
  id bigserial PRIMARY KEY,
  email citext NOT NULL UNIQUE,
  password_hash text NOT NULL,
  created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);

DELETE FROM review.reviews;

ALTER TABLE review.reviews DROP CONSTRAINT reviews_user_id_business_id_key;

ALTER TABLE review.reviews
  ALTER COLUMN user_id TYPE bigint USING NULL::bigint;

ALTER TABLE review.reviews
  ADD CONSTRAINT reviews_user_id_business_id_key UNIQUE (user_id, business_id);

ALTER TABLE review.reviews
  ADD CONSTRAINT reviews_user_id_fkey
  FOREIGN KEY (user_id) REFERENCES auth.users (id) ON DELETE RESTRICT;
