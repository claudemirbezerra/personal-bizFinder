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
