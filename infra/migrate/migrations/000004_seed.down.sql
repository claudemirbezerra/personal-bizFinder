DELETE FROM review.reviews
WHERE business_id IN (
  SELECT id FROM business.businesses
  WHERE name IN ('Padaria Estrela', 'Cafe do Porto', 'Hamburgueria Norte')
);

DELETE FROM business.businesses
WHERE name IN ('Padaria Estrela', 'Cafe do Porto', 'Hamburgueria Norte');
