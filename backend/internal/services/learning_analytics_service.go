package services

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// AttemptEventInput là dữ liệu một sự kiện trả lời câu hỏi từ client.
type AttemptEventInput struct {
	SessionID      uuid.UUID  `json:"session_id" binding:"required"`
	QuestionID     uuid.UUID  `json:"question_id" binding:"required"`
	LessonID       *uuid.UUID `json:"lesson_id"`
	ProblemTypeID  uuid.UUID  `json:"problem_type_id" binding:"required"`
	SelectedOption string     `json:"selected_option"`
	IsCorrect      bool       `json:"is_correct"`
	ErrorTag       *string    `json:"error_tag"`
	ResponseTimeMs int        `json:"response_time_ms"`
	HintViews      int16      `json:"hint_views"`
	SolutionViewed bool       `json:"solution_viewed"`
	AttemptNo      int16      `json:"attempt_no"`
}

// WeakPointResult đại diện cho 1 dạng bài yếu và error_tag phổ biến nhất của học sinh.
type WeakPointResult struct {
	ProblemTypeID uuid.UUID `json:"problem_type_id"`
	ProblemType   string    `json:"problem_type"`
	Total         int       `json:"total"`
	Wrong         int       `json:"wrong"`
	WrongRatePct  float64   `json:"wrong_rate_pct"`
	WeaknessScore float64   `json:"weakness_score"`
	TopErrorTag   *string   `json:"top_error_tag"`
	TopErrorCount int       `json:"top_error_count"`
}

// ErrorPatternResult phân loại mẫu lỗi theo dạng bài (knowledge_gap / careless / hint_dependent / mastered).
type ErrorPatternResult struct {
	ProblemTypeID    uuid.UUID `json:"problem_type_id"`
	ProblemType      string    `json:"problem_type"`
	Total            int       `json:"total"`
	Wrong            int       `json:"wrong"`
	FastWrong        int       `json:"fast_wrong"`
	MaxSameErrorTag  int       `json:"max_same_error_tag"`
	PatternLabel     string    `json:"pattern_label"`
}

// HintDependencyResult đo lường chỉ số phụ thuộc gợi ý (HDI) theo dạng bài.
type HintDependencyResult struct {
	ProblemTypeID      uuid.UUID `json:"problem_type_id"`
	ProblemType        string    `json:"problem_type"`
	IndependentCorrect int       `json:"independent_correct"`
	AssistedCorrect    int       `json:"assisted_correct"`
	AvgHintsToSolve    float64   `json:"avg_hints_to_solve"`
	HDI                float64   `json:"hdi"`
}

// BottleneckResult đại diện cho câu hỏi/bài học có tỷ lệ sai bất thường trên diện rộng.
type BottleneckResult struct {
	QuestionID          uuid.UUID  `json:"question_id"`
	LessonID            *uuid.UUID `json:"lesson_id"`
	ProblemTypeID       uuid.UUID  `json:"problem_type_id"`
	DistinctUsers       int        `json:"distinct_users"`
	WrongRate           float64    `json:"wrong_rate"`
	TopStudentWrongRate float64    `json:"top_student_wrong_rate"`
}

// ParentReport tổng hợp năng lực học sinh theo tuần/tháng/3 tháng để báo cáo phụ huynh.
type ParentReport struct {
	Period             string            `json:"period"`
	Days               int               `json:"days"`
	TotalAttempts      int               `json:"total_attempts"`
	CorrectCount       int               `json:"correct_count"`
	AccuracyPct        float64           `json:"accuracy_pct"`
	AccuracyDeltaPct   float64           `json:"accuracy_delta_pct"`
	IndependentCorrect int               `json:"independent_correct"`
	AssistedCorrect    int               `json:"assisted_correct"`
	AvgHDI             float64           `json:"avg_hdi"`
	ActiveDays         int               `json:"active_days"`
	AvgTimeRatio       float64           `json:"avg_time_ratio"`
	MasteredCount      int               `json:"mastered_count"`
	KnowledgeGapCount  int               `json:"knowledge_gap_count"`
	CarelessCount      int               `json:"careless_count"`
	TopWeakPoints      []WeakPointResult `json:"top_weak_points"`
}

type LearningAnalyticsService struct {
	db *gorm.DB
}

func NewLearningAnalyticsService(db *gorm.DB) *LearningAnalyticsService {
	return &LearningAnalyticsService{db: db}
}

// RecordAttempts lưu hàng loạt sự kiện làm bài của một học sinh trong transaction.
func (s *LearningAnalyticsService) RecordAttempts(ctx context.Context, userID uuid.UUID, events []AttemptEventInput) error {
	if s.db == nil {
		return fmt.Errorf("database not initialized")
	}
	if len(events) == 0 {
		return nil
	}

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, ev := range events {
			if ev.AttemptNo <= 0 {
				ev.AttemptNo = 1
			}
			if ev.ResponseTimeMs < 0 {
				ev.ResponseTimeMs = 0
			}
			if ev.HintViews < 0 {
				ev.HintViews = 0
			}
			var errTag any
			if !ev.IsCorrect && ev.ErrorTag != nil && *ev.ErrorTag != "" {
				errTag = *ev.ErrorTag
			}

			if err := tx.Exec(
				`INSERT INTO question_attempt_events (
					user_id, session_id, question_id, lesson_id, problem_type_id,
					selected_option, is_correct, error_tag, response_time_ms,
					hint_views, solution_viewed, attempt_no
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				userID, ev.SessionID, ev.QuestionID, ev.LessonID, ev.ProblemTypeID,
				ev.SelectedOption, ev.IsCorrect, errTag, ev.ResponseTimeMs,
				ev.HintViews, ev.SolutionViewed, ev.AttemptNo,
			).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetWeakPoints trả về top dạng bài yếu nhất và error_tag phổ biến nhất của học sinh.
func (s *LearningAnalyticsService) GetWeakPoints(ctx context.Context, userID uuid.UUID, days, limit int) ([]WeakPointResult, error) {
	if days <= 0 {
		days = 30
	}
	if limit <= 0 || limit > 50 {
		limit = 5
	}
	since := time.Now().AddDate(0, 0, -days)

	var results []WeakPointResult
	err := s.db.WithContext(ctx).Raw(`
		WITH base AS (
			SELECT
				problem_type_id,
				COUNT(*)::int AS total,
				COUNT(*) FILTER (WHERE NOT is_correct)::int AS wrong
			FROM question_attempt_events
			WHERE user_id = ? AND created_at >= ?
			GROUP BY problem_type_id
		),
		top_err AS (
			SELECT DISTINCT ON (problem_type_id)
				problem_type_id,
				error_tag,
				COUNT(*)::int AS err_count
			FROM question_attempt_events
			WHERE user_id = ? AND NOT is_correct AND error_tag IS NOT NULL AND created_at >= ?
			GROUP BY problem_type_id, error_tag
			ORDER BY problem_type_id, err_count DESC
		)
		SELECT
			b.problem_type_id,
			pt.name AS problem_type,
			b.total,
			b.wrong,
			ROUND((b.wrong::numeric / NULLIF(b.total, 0)) * 100, 1) AS wrong_rate_pct,
			ROUND((((b.wrong + 1.0) / (b.total + 2.0)) * LN(b.total + 1))::numeric, 4) AS weakness_score,
			te.error_tag AS top_error_tag,
			COALESCE(te.err_count, 0) AS top_error_count
		FROM base b
		JOIN problem_types pt ON pt.id = b.problem_type_id
		LEFT JOIN top_err te ON te.problem_type_id = b.problem_type_id
		ORDER BY weakness_score DESC
		LIMIT ?`,
		userID, since, userID, since, limit,
	).Scan(&results).Error
	return results, err
}

// GetParentReport tổng hợp báo cáo tuần (7d), tháng (30d) hoặc quý (90d) cho phụ huynh.
// GetErrorPatterns phân loại mẫu lỗi (hổng kiến thức vs bất cẩn vs phụ thuộc gợi ý).
func (s *LearningAnalyticsService) GetErrorPatterns(ctx context.Context, userID uuid.UUID, days int) ([]ErrorPatternResult, error) {
	if days <= 0 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days)

	var results []ErrorPatternResult
	err := s.db.WithContext(ctx).Raw(`
		WITH tagged AS (
			SELECT
				e.problem_type_id,
				e.is_correct,
				e.response_time_ms,
				e.hint_views,
				e.solution_viewed,
				COUNT(*) FILTER (WHERE NOT e.is_correct AND e.error_tag IS NOT NULL)
					OVER (PARTITION BY e.user_id, e.problem_type_id, e.error_tag) AS tag_cnt
			FROM question_attempt_events e
			WHERE e.user_id = ? AND e.created_at >= ?
		),
		agg AS (
			SELECT
				t.problem_type_id,
				pt.name AS problem_type,
				COUNT(*)::int AS total,
				COUNT(*) FILTER (WHERE NOT t.is_correct)::int AS wrong,
				COUNT(*) FILTER (WHERE t.is_correct AND t.hint_views = 0 AND NOT t.solution_viewed)::int AS independent_correct,
				COUNT(*) FILTER (WHERE t.is_correct AND (t.hint_views > 0 OR t.solution_viewed))::int AS assisted_correct,
				COUNT(*) FILTER (WHERE NOT t.is_correct AND t.response_time_ms < pt.expected_time_s * 350)::int AS fast_wrong,
				COALESCE(MAX(t.tag_cnt), 0)::int AS max_same_error_tag
			FROM tagged t
			JOIN problem_types pt ON pt.id = t.problem_type_id
			GROUP BY t.problem_type_id, pt.name
		)
		SELECT
			problem_type_id,
			problem_type,
			total,
			wrong,
			fast_wrong,
			max_same_error_tag,
			CASE
				WHEN total >= 4 AND (independent_correct::numeric / NULLIF(total, 0)) >= 0.8 THEN 'mastered'
				WHEN (independent_correct + assisted_correct) > 0
					AND (assisted_correct::numeric / NULLIF(independent_correct + assisted_correct, 0)) > 0.5 THEN 'hint_dependent'
				WHEN total >= 4 AND (wrong::numeric / NULLIF(total, 0)) >= 0.5 AND max_same_error_tag >= 2 THEN 'knowledge_gap'
				WHEN fast_wrong > 0 AND (fast_wrong::numeric / NULLIF(wrong, 0)) >= 0.5 THEN 'careless'
				ELSE 'developing'
			END AS pattern_label
		FROM agg
		ORDER BY wrong DESC, total DESC`,
		userID, since,
	).Scan(&results).Error
	return results, err
}

// GetParentReport tổng hợp báo cáo tuần (7d), tháng (30d) hoặc quý (90d) cho phụ huynh.
// GetHintDependency tính chỉ số phụ thuộc gợi ý (HDI) của học sinh theo dạng bài.
func (s *LearningAnalyticsService) GetHintDependency(ctx context.Context, userID uuid.UUID) ([]HintDependencyResult, error) {
	var results []HintDependencyResult
	err := s.db.WithContext(ctx).Raw(`
		SELECT
			e.problem_type_id,
			pt.name AS problem_type,
			COUNT(*) FILTER (WHERE e.is_correct AND e.hint_views = 0 AND NOT e.solution_viewed)::int AS independent_correct,
			COUNT(*) FILTER (WHERE e.is_correct AND (e.hint_views > 0 OR e.solution_viewed))::int AS assisted_correct,
			COALESCE(ROUND(AVG(e.hint_views) FILTER (WHERE e.is_correct)::numeric, 2), 0) AS avg_hints_to_solve,
			COALESCE(ROUND(
				COUNT(*) FILTER (WHERE e.is_correct AND (e.hint_views > 0 OR e.solution_viewed))::numeric
				/ NULLIF(COUNT(*) FILTER (WHERE e.is_correct), 0),
				3
			), 0) AS hdi
		FROM question_attempt_events e
		JOIN problem_types pt ON pt.id = e.problem_type_id
		WHERE e.user_id = ?
		GROUP BY e.problem_type_id, pt.name
		HAVING COUNT(*) FILTER (WHERE e.is_correct) >= 3
		ORDER BY hdi DESC`,
		userID,
	).Scan(&results).Error
	return results, err
}

// GetParentReport tổng hợp báo cáo tuần (7d), tháng (30d) hoặc quý (90d) cho phụ huynh.
// DetectBottlenecks phát hiện các câu hỏi có tỷ lệ sai bất thường trên diện rộng (kể cả học sinh giỏi).
func (s *LearningAnalyticsService) DetectBottlenecks(ctx context.Context, days, minUsers int) ([]BottleneckResult, error) {
	if days <= 0 {
		days = 30
	}
	if minUsers <= 0 {
		minUsers = 30
	}
	since := time.Now().AddDate(0, 0, -days)

	var results []BottleneckResult
	err := s.db.WithContext(ctx).Raw(`
		WITH user_ability AS (
			SELECT
				user_id,
				AVG(CASE WHEN is_correct THEN 1.0 ELSE 0.0 END) AS overall_acc
			FROM question_attempt_events
			WHERE created_at >= ?
			GROUP BY user_id
			HAVING COUNT(*) >= 10
		),
		question_stats AS (
			SELECT
				e.question_id,
				e.lesson_id,
				e.problem_type_id,
				COUNT(DISTINCT e.user_id)::int AS distinct_users,
				ROUND(AVG(CASE WHEN NOT e.is_correct THEN 1.0 ELSE 0.0 END)::numeric, 4) AS wrong_rate,
				COALESCE(ROUND(
					AVG(CASE WHEN NOT e.is_correct THEN 1.0 ELSE 0.0 END)
						FILTER (WHERE ua.overall_acc >= 0.8)::numeric,
					4
				), 0) AS top_student_wrong_rate
			FROM question_attempt_events e
			LEFT JOIN user_ability ua ON ua.user_id = e.user_id
			WHERE e.created_at >= ?
			GROUP BY e.question_id, e.lesson_id, e.problem_type_id
			HAVING COUNT(DISTINCT e.user_id) >= ?
		)
		SELECT *
		FROM question_stats
		WHERE wrong_rate >= 0.70
		  AND top_student_wrong_rate >= 0.40
		ORDER BY top_student_wrong_rate DESC, wrong_rate DESC`,
		since, since, minUsers,
	).Scan(&results).Error
	return results, err
}

// GetParentReport tổng hợp báo cáo tuần (7d), tháng (30d) hoặc quý (90d) cho phụ huynh.
func (s *LearningAnalyticsService) GetParentReport(ctx context.Context, userID uuid.UUID, period string) (*ParentReport, error) {
	days := 30
	switch period {
	case "week":
		days = 7
	case "quarter":
		days = 90
	default:
		period = "month"
		days = 30
	}

	now := time.Now()
	since := now.AddDate(0, 0, -days)
	prevSince := since.AddDate(0, 0, -days)

	report := &ParentReport{
		Period:        period,
		Days:          days,
		TopWeakPoints: []WeakPointResult{},
	}

	type aggRow struct {
		TotalAttempts      int     `gorm:"column:total_attempts"`
		CorrectCount       int     `gorm:"column:correct_count"`
		IndependentCorrect int     `gorm:"column:independent_correct"`
		AssistedCorrect    int     `gorm:"column:assisted_correct"`
		ActiveDays         int     `gorm:"column:active_days"`
		AvgTimeRatio       float64 `gorm:"column:avg_time_ratio"`
		AvgHDI             float64 `gorm:"column:avg_hdi"`
	}
	var cur aggRow
	if err := s.db.WithContext(ctx).Raw(`
		SELECT
			COUNT(*)::int AS total_attempts,
			COUNT(*) FILTER (WHERE e.is_correct)::int AS correct_count,
			COUNT(*) FILTER (WHERE e.is_correct AND e.hint_views = 0 AND NOT e.solution_viewed)::int AS independent_correct,
			COUNT(*) FILTER (WHERE e.is_correct AND (e.hint_views > 0 OR e.solution_viewed))::int AS assisted_correct,
			COUNT(DISTINCT DATE(e.created_at))::int AS active_days,
			COALESCE(ROUND(AVG(e.response_time_ms::numeric / NULLIF(pt.expected_time_s * 1000, 0)), 2), 0) AS avg_time_ratio,
			COALESCE(ROUND(
				COUNT(*) FILTER (WHERE e.is_correct AND (e.hint_views > 0 OR e.solution_viewed))::numeric
				/ NULLIF(COUNT(*) FILTER (WHERE e.is_correct), 0),
				3
			), 0) AS avg_hdi
		FROM question_attempt_events e
		JOIN problem_types pt ON pt.id = e.problem_type_id
		WHERE e.user_id = ? AND e.created_at >= ?`,
		userID, since,
	).Scan(&cur).Error; err != nil {
		return nil, err
	}

	report.TotalAttempts = cur.TotalAttempts
	report.CorrectCount = cur.CorrectCount
	report.IndependentCorrect = cur.IndependentCorrect
	report.AssistedCorrect = cur.AssistedCorrect
	report.ActiveDays = cur.ActiveDays
	report.AvgTimeRatio = cur.AvgTimeRatio
	report.AvgHDI = cur.AvgHDI
	if cur.TotalAttempts > 0 {
		report.AccuracyPct = float64(int(float64(cur.CorrectCount)/float64(cur.TotalAttempts)*1000+0.5)) / 10
	}

	// So sánh độ chính xác với kỳ liền trước
	var prevAcc float64
	if err := s.db.WithContext(ctx).Raw(`
		SELECT COALESCE(ROUND(AVG(CASE WHEN is_correct THEN 100.0 ELSE 0.0 END)::numeric, 1), 0)
		FROM question_attempt_events
		WHERE user_id = ? AND created_at >= ? AND created_at < ?`,
		userID, prevSince, since,
	).Scan(&prevAcc).Error; err == nil && prevAcc > 0 {
		report.AccuracyDeltaPct = float64(int((report.AccuracyPct-prevAcc)*10+0.5)) / 10
	}

	patterns, err := s.GetErrorPatterns(ctx, userID, days)
	if err == nil {
		for _, p := range patterns {
			switch p.PatternLabel {
			case "mastered":
				report.MasteredCount++
			case "knowledge_gap":
				report.KnowledgeGapCount++
			case "careless":
				report.CarelessCount++
			}
		}
	}

	weakPoints, err := s.GetWeakPoints(ctx, userID, days, 3)
	if err == nil && weakPoints != nil {
		report.TopWeakPoints = weakPoints
	}

	return report, nil
}

// CleanupOldAttemptEvents xóa các sự kiện thô cũ hơn retentionDays (mặc định 90 ngày).
func (s *LearningAnalyticsService) CleanupOldAttemptEvents(ctx context.Context, retentionDays int) (int64, error) {
	if retentionDays <= 0 {
		retentionDays = 90
	}
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	res := s.db.WithContext(ctx).Exec(
		`DELETE FROM question_attempt_events WHERE created_at < ?`,
		cutoff,
	)
	return res.RowsAffected, res.Error
}
