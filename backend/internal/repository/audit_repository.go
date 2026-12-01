// backend/internal/repository/audit_repository.go
// AuditLog repository：稽核紀錄只提供新增（SDP-190）

package repository

import (
	"gorm.io/gorm"

	"littleduck-backend/internal/model"
)

// AuditRepository 稽核紀錄資料存取介面
type AuditRepository interface {
	// Create 新增一筆稽核紀錄
	Create(entry *model.AuditLog) error
}

// gormAuditRepository AuditRepository 的 GORM 實作
type gormAuditRepository struct {
	db *gorm.DB
}

// NewAuditRepository 建立 GORM 版 AuditRepository
func NewAuditRepository(db *gorm.DB) AuditRepository {
	return &gormAuditRepository{db: db}
}

// Create 新增紀錄
func (r *gormAuditRepository) Create(entry *model.AuditLog) error {
	return r.db.Create(entry).Error
}
