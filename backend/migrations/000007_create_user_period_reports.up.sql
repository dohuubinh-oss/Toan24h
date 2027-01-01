CREATE TABLE IF NOT EXISTS user_period_reports (
    user_id              UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    period_type          VARCHAR(16) NOT NULL,         -- 'week' | 'month'
    period_start         DATE NOT NULL,                -- Ngày đầu tuần / đầu tháng
    total_attempts       INT NOT NULL DEFAULT 0,
    correct_count        INT NOT NULL DEFAULT 0,
    independent_correct  INT NOT NULL DEFAULT 0,
    assisted_correct     INT NOT NULL DEFAULT 0,
    avg_hdi              NUMERIC(4, 3) NOT NULL DEFAULT 0,
    knowledge_gap_count  SMALLINT NOT NULL DEFAULT 0,
    careless_count       SMALLINT NOT NULL DEFAULT 0,
    top_weak_points      JSONB NOT NULL DEFAULT '[]'::jsonb,
    active_days          SMALLINT NOT NULL DEFAULT 0,
    avg_time_ratio       NUMERIC(4, 2) NOT NULL DEFAULT 0,
    mastered_count       SMALLINT NOT NULL DEFAULT 0,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, period_type, period_start)
);

CREATE INDEX IF NOT EXISTS idx_upr_user_period
    ON user_period_reports (user_id, period_type, period_start DESC);
