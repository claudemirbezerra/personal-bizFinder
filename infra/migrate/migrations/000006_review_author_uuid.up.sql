-- Numeric authors cannot become realm subjects. Businesses stay.
DELETE FROM review.reviews;

ALTER TABLE review.reviews DROP CONSTRAINT reviews_user_id_fkey;
ALTER TABLE review.reviews DROP CONSTRAINT reviews_user_id_business_id_key;

-- NULL::uuid is valid only because the table is empty. Old numeric authors are not converted.
ALTER TABLE review.reviews
  ALTER COLUMN user_id TYPE uuid USING NULL::uuid;

ALTER TABLE review.reviews
  ADD CONSTRAINT reviews_user_id_business_id_key UNIQUE (user_id, business_id);

DROP TABLE auth.users;
