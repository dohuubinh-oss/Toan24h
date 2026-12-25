package services

import (
	"encoding/json"
	"testing"
)

func TestListAndGetExamMatrix(t *testing.T) {
	list, err := ListExamMatrices()
	if err != nil {
		t.Fatalf("ListExamMatrices failed: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("expected at least 1 embedded exam matrix")
	}

	m, err := GetExamMatrix("lop_9_cuoi_ki_1")
	if err != nil {
		t.Fatalf("GetExamMatrix failed: %v", err)
	}
	if m.Grade != "9" || m.DurationMinutes != 90 || m.TotalPoints != 10.0 {
		t.Fatalf("unexpected matrix metadata: %+v", m)
	}
	if len(m.Items) != 11 {
		t.Fatalf("expected 11 items in lop_9_cuoi_ki_1, got %d", len(m.Items))
	}

	if _, err := GetExamMatrix("../etc/passwd"); err == nil {
		t.Fatal("expected error for invalid matrix id")
	}
}

func TestSanitizeJSONBackslashes(t *testing.T) {
	raw := `[{"code":"C1","content":"Tìm $x \\in \\mathbb{Z}$ sao cho $\\sqrt{x} = 2$ và $\\frac{1}{2}$","correctAnswer":"4","solutionGuide":"$x \\in \\mathbb{Z}$"}]`
	// Simulate unescaped \i, \s, \m from AI
	broken := `[{"code":"C1","content":"Tìm $x \in \mathbb{Z}$ sao cho $\sqrt{x} = 2$","correctAnswer":"4","solutionGuide":"ok\nline2"}]`
	_ = raw

	fixed := sanitizeJSONBackslashes(broken)
	var out []GeneratedMatrixQuestion
	if err := json.Unmarshal([]byte(fixed), &out); err != nil {
		t.Fatalf("expected sanitized JSON to unmarshal, got error: %v\nfixed: %s", err, fixed)
	}
	if len(out) != 1 || out[0].Code != "C1" {
		t.Fatalf("unexpected unmarshal result: %+v", out)
	}
}
