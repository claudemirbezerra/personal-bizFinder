-- Local smoke-test data. Password for both users is "password" (bcrypt).
INSERT INTO auth.users (email, password_hash)
VALUES
  ('ada@example.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy'),
  ('grace@example.com', '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy')
ON CONFLICT (email) DO NOTHING;

INSERT INTO business.businesses (name, description, category, city, state, country, lat, lng)
SELECT v.name, v.description, v.category, v.city, v.state, v.country, v.lat, v.lng
FROM (
  VALUES
    ('Padaria Estrela', 'Pão e café da manhã', 'bakery', 'Sao Paulo', 'SP', 'BR', -23.5505, -46.6333),
    ('Cafe do Porto', 'Café e doces', 'cafe', 'Sao Paulo', 'SP', 'BR', -23.5614, -46.6560),
    ('Hamburgueria Norte', 'Hambúrgueres', 'restaurant', 'Curitiba', 'PR', 'BR', -25.4284, -49.2733)
) AS v(name, description, category, city, state, country, lat, lng)
WHERE NOT EXISTS (
  SELECT 1 FROM business.businesses b WHERE b.name = v.name
);

INSERT INTO review.reviews (user_id, business_id, rating, comment)
SELECT u.id, b.id, 5, 'Pão fresco e café bom.'
FROM auth.users u
JOIN business.businesses b ON b.name = 'Padaria Estrela'
WHERE u.email = 'ada@example.com'
ON CONFLICT (user_id, business_id) DO NOTHING;
