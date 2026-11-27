package model

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Setup struct {
	ID            uint  `json:"id" gorm:"primaryKey"`
	InitializedAt int64 `json:"initialized_at" gorm:"type:bigint;not null"`
}

// AutoMigrate leaves obsolete columns in place; the old NOT NULL column prevents new setup records.
func dropLegacySetupVersion(db *gorm.DB, table string) error {
	if !db.Migrator().HasColumn(table, "version") {
		return nil
	}
	// Native DROP COLUMN also preserves unrelated indexes and triggers on the bundled SQLite.
	return db.Exec("ALTER TABLE ? DROP COLUMN ?", clause.Table{Name: table}, clause.Column{Name: "version"}).Error
}

func GetSetup() *Setup {
	var setup Setup
	err := DB.First(&setup).Error
	if err != nil {
		return nil
	}
	return &setup
}
