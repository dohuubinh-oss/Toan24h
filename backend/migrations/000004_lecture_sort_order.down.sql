DROP INDEX IF EXISTS idx_lecture_grade_sort_order;

ALTER TABLE lectures
  DROP COLUMN IF EXISTS sort_order;
