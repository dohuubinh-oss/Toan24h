package config

import (
	"reflect"
	"testing"

	"github.com/modeptrai/exam-model-backend/internal/models"
	"github.com/stretchr/testify/assert"
)

func TestCoreModels_IncludesAllRequiredModelsWithoutDuplicates(t *testing.T) {
	coreModels := CoreModels()

	expectedTypes := []reflect.Type{
		reflect.TypeOf(&models.User{}),
		reflect.TypeOf(&models.Lecture{}),
		reflect.TypeOf(&models.Question{}),
		reflect.TypeOf(&models.Exam{}),
		reflect.TypeOf(&models.Submission{}),
		reflect.TypeOf(&models.LectureBookmark{}),
		reflect.TypeOf(&models.Notification{}),
		reflect.TypeOf(&models.AuditLog{}),
		reflect.TypeOf(&models.Transaction{}),
		reflect.TypeOf(&models.XPTransaction{}),
		reflect.TypeOf(&models.Voucher{}),
		reflect.TypeOf(&models.VoucherUsage{}),
	}

	seen := make(map[reflect.Type]int)
	for _, m := range coreModels {
		typ := reflect.TypeOf(m)
		seen[typ]++
	}

	assert.Len(t, coreModels, len(expectedTypes), "CoreModels should contain exactly the expected unique core models")
	for _, exp := range expectedTypes {
		assert.Equal(t, 1, seen[exp], "Expected model %s to appear exactly once in CoreModels", exp)
	}
}

func TestMigrateDB_NilDBReturnsError(t *testing.T) {
	err := MigrateDB(nil)
	assert.Error(t, err)
}
