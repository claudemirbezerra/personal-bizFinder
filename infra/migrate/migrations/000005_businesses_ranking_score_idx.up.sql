CREATE INDEX IF NOT EXISTS idx_businesses_ranking_score
  ON business.businesses (ranking_score DESC, id ASC);
