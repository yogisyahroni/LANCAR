-- +goose Up
-- Hybrid retrieval indexes for search-service. Trigram indexes give typo
-- tolerance ("nasi gorengg"), the generated tsvector column gives lexical
-- ranking. The generated column keeps the document text in one place, so the
-- index cannot drift from the row it ranks.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

ALTER TABLE search_documents
    ADD COLUMN IF NOT EXISTS search_vector tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', COALESCE(title, '') || ' ' || COALESCE(searchable_text, ''))
    ) STORED;

CREATE INDEX IF NOT EXISTS idx_search_documents_title_trgm
    ON search_documents USING gin (title gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_search_documents_searchable_trgm
    ON search_documents USING gin (searchable_text gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_search_documents_search_vector
    ON search_documents USING gin (search_vector);

-- No embedding column: the pgvector extension is not available in the running
-- PostgreSQL 15 image, so vector search is not part of this ranker. Ranking is
-- lexical (ts_rank_cd) plus fuzzy (pg_trgm) only.

-- +goose Down
DROP INDEX IF EXISTS idx_search_documents_search_vector;
DROP INDEX IF EXISTS idx_search_documents_searchable_trgm;
DROP INDEX IF EXISTS idx_search_documents_title_trgm;
ALTER TABLE search_documents DROP COLUMN IF EXISTS search_vector;
