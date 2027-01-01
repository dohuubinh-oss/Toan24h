-- 1. Danh mục dạng bài chuẩn hóa (problem_types)
CREATE TABLE IF NOT EXISTS problem_types (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code            VARCHAR(64) NOT NULL UNIQUE,
    name            VARCHAR(255) NOT NULL,
    lesson_id       UUID,
    grade           SMALLINT NOT NULL DEFAULT 6,
    expected_time_s INT NOT NULL DEFAULT 60,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2. Danh mục lỗi sai điển hình (error_tags)
CREATE TABLE IF NOT EXISTS error_tags (
    code            VARCHAR(64) PRIMARY KEY,
    label           VARCHAR(255) NOT NULL,
    remediation_tip TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 3. Bảng sự kiện làm bài (append-only, nguồn sự thật cho Learning Analytics)
CREATE TABLE IF NOT EXISTS question_attempt_events (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_id       UUID NOT NULL,
    question_id      UUID NOT NULL,
    lesson_id        UUID,
    problem_type_id  UUID NOT NULL REFERENCES problem_types(id) ON DELETE RESTRICT,
    selected_option  VARCHAR(16),
    is_correct       BOOLEAN NOT NULL,
    error_tag        VARCHAR(64) REFERENCES error_tags(code) ON DELETE SET NULL,
    response_time_ms INT NOT NULL DEFAULT 0,
    hint_views       SMALLINT NOT NULL DEFAULT 0,
    solution_viewed  BOOLEAN NOT NULL DEFAULT false,
    attempt_no       SMALLINT NOT NULL DEFAULT 1,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_qae_user_ptype_time
    ON question_attempt_events (user_id, problem_type_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_qae_question_time
    ON question_attempt_events (question_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_qae_user_error_tag
    ON question_attempt_events (user_id, error_tag)
    WHERE error_tag IS NOT NULL;

-- 4. Bảng tổng hợp theo học sinh × dạng bài
CREATE TABLE IF NOT EXISTS user_problem_type_stats (
    user_id             UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    problem_type_id     UUID NOT NULL REFERENCES problem_types(id) ON DELETE CASCADE,
    total_attempts      INT NOT NULL DEFAULT 0,
    wrong_attempts      INT NOT NULL DEFAULT 0,
    independent_correct INT NOT NULL DEFAULT 0,
    assisted_correct    INT NOT NULL DEFAULT 0,
    top_error_tag       VARCHAR(64),
    pattern_label       VARCHAR(32),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, problem_type_id)
);

-- 5. Bảng cảnh báo điểm nghẽn lộ trình (câu hỏi / bài học có tỷ lệ sai bất thường diện rộng)
CREATE TABLE IF NOT EXISTS content_bottleneck_alerts (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    question_id            UUID NOT NULL,
    lesson_id              UUID,
    problem_type_id        UUID,
    distinct_users         INT NOT NULL,
    wrong_rate             NUMERIC(5, 4) NOT NULL,
    top_student_wrong_rate NUMERIC(5, 4) NOT NULL,
    status                 VARCHAR(32) NOT NULL DEFAULT 'open',
    detected_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at            TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_cba_status_detected
    ON content_bottleneck_alerts (status, detected_at DESC);
