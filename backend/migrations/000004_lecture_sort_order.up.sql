ALTER TABLE lectures
  ADD COLUMN IF NOT EXISTS sort_order INTEGER NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_lecture_grade_sort_order
  ON lectures (grade, sort_order);

-- Backfill existing lectures sequentially per grade based on created_at order
WITH ranked AS (
  SELECT id, ROW_NUMBER() OVER (PARTITION BY grade ORDER BY created_at ASC, id ASC) AS rn
  FROM lectures
  WHERE deleted_at IS NULL AND sort_order = 0
)
UPDATE lectures l
SET sort_order = r.rn
FROM ranked r
WHERE l.id = r.id;
