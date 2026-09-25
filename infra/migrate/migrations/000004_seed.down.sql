DELETE FROM review.reviews
WHERE user_id IN (
  SELECT id FROM auth.users WHERE email IN ('ada@example.com', 'grace@example.com')
);

DELETE FROM business.businesses
WHERE name IN ('Padaria Estrela', 'Cafe do Porto', 'Hamburgueria Norte');

DELETE FROM auth.users
WHERE email IN ('ada@example.com', 'grace@example.com');
