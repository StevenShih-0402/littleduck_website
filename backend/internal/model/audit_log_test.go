// backend/internal/model/audit_log_test.go
// AuditLog model 單元測試：已註冊 AutoMigrate、表名、欄位長度與「只新增」的結構

package model

import (
	"reflect"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func parseAuditSchema(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := schema.Parse(&AuditLog{}, &sync.Map{}, schema.NamingStrategy{})
	if err != nil {
		t.Fatalf("解析 schema 失敗: %v", err)
	}
	return s
}

func TestAuditLog_RegisteredForAutoMigrate(t *testing.T) {
	for _, m := range All() {
		if reflect.TypeOf(m) == reflect.TypeOf(&AuditLog{}) {
			return
		}
	}
	t.Error("AuditLog 應註冊到 AutoMigrate 清單")
}

func TestAuditLog_TableAndColumns(t *testing.T) {
	s := parseAuditSchema(t)

	if s.Table != "audit_logs" {
		t.Errorf("表名 = %q, want audit_logs", s.Table)
	}
	sizes := map[string]int{"actor": 64, "action": 64, "target": 128, "result": 16, "ip": 64, "user_agent": 512}
	for col, want := range sizes {
		f := s.LookUpField(col)
		if f == nil || f.Size != want {
			t.Errorf("%s 欄位長度應為 %d，得到 %+v", col, want, f)
		}
	}
	for _, col := range []string{"created_at", "status_code", "id"} {
		if s.LookUpField(col) == nil {
			t.Errorf("缺少欄位 %s", col)
		}
	}
}

func TestAuditLog_NoUpdateOrSoftDeleteColumns(t *testing.T) {
	s := parseAuditSchema(t)

	for _, col := range []string{"updated_at", "deleted_at"} {
		if s.LookUpField(col) != nil {
			t.Errorf("稽核紀錄只新增，不應有 %s", col)
		}
	}
}
