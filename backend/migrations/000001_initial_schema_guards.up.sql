-- Baseline schema guards and indexes for existing production/dev databases.
-- Safe and idempotent to run on both fresh and existing databases.

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint c
        WHERE c.conname = 'fk_questions_sub_questions'
          AND c.confdeltype != 'c'
    ) THEN
        ALTER TABLE questions DROP CONSTRAINT fk_questions_sub_questions;
        ALTER TABLE questions ADD CONSTRAINT fk_questions_sub_questions
            FOREIGN KEY (parent_id) REFERENCES questions(id) ON DELETE CASCADE;
    END IF;
END $$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'vector')
       AND EXISTS (SELECT 1 FROM information_schema.tables WHERE table_name = 'faq_documents') THEN
        CREATE INDEX IF NOT EXISTS idx_faq_documents_embedding_hnsw
            ON faq_documents USING hnsw (embedding vector_cosine_ops);
    END IF;
END $$;
