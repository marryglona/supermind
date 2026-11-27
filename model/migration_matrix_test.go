package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SuperMind/supermind/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestMigrationMatrix(t *testing.T) {
	oldDB, oldLogDB := DB, LOG_DB
	oldMain, oldLog := common.MainDatabaseType(), common.LogDatabaseType()
	oldSQLite := common.SQLitePath
	t.Cleanup(func() {
		DB, LOG_DB = oldDB, oldLogDB
		common.SetDatabaseTypes(oldMain, oldLog)
		common.SQLitePath = oldSQLite
	})

	tests := []struct {
		name   string
		dbType common.DatabaseType
		db     func(t *testing.T) *gorm.DB
	}{
		{name: "sqlite", dbType: common.DatabaseTypeSQLite, db: func(t *testing.T) *gorm.DB {
			common.SQLitePath = filepath.Join(t.TempDir(), "migration.db")
			db, err := gorm.Open(sqlite.Open(common.SQLitePath), newGormConfig(true))
			require.NoError(t, err)
			return db
		}},
		{name: "mysql", dbType: common.DatabaseTypeMySQL, db: func(t *testing.T) *gorm.DB {
			dsn := os.Getenv("TEST_MYSQL_DSN")
			require.NotEmpty(t, dsn)
			db, err := gorm.Open(mysqlMigrationDialector{mysql.Dialector{Config: &mysql.Config{DSN: dsn}}}, newGormConfig(true))
			require.NoError(t, err)
			return db
		}},
		{name: "postgres", dbType: common.DatabaseTypePostgreSQL, db: func(t *testing.T) *gorm.DB {
			dsn := os.Getenv("TEST_POSTGRES_DSN")
			require.NotEmpty(t, dsn)
			db, err := gorm.Open(postgresMigrationDialector{postgres.Dialector{Config: &postgres.Config{DSN: dsn, PreferSimpleProtocol: true}}}, newGormConfig(false))
			require.NoError(t, err)
			return db
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.dbType == common.DatabaseTypeMySQL && os.Getenv("TEST_MYSQL_DSN") == "" {
				t.Skip("TEST_MYSQL_DSN is not configured")
			}
			if test.dbType == common.DatabaseTypePostgreSQL && os.Getenv("TEST_POSTGRES_DSN") == "" {
				t.Skip("TEST_POSTGRES_DSN is not configured")
			}
			DB = test.db(t)
			LOG_DB = DB
			common.SetDatabaseTypes(test.dbType, test.dbType)
			initCol()
			t.Cleanup(func() { _ = closeDB(DB) })
			require.NoError(t, migrateDB())
			setup := Setup{InitializedAt: 123}
			require.NoError(t, DB.Create(&setup).Error)
			plan := SubscriptionPlan{Title: "legacy", PriceAmount: 12.345678}
			require.NoError(t, DB.Create(&plan).Error)
			require.NoError(t, DB.Exec("ALTER TABLE setups ADD COLUMN version varchar(50) NOT NULL DEFAULT 'legacy'").Error)
			if test.dbType == common.DatabaseTypeMySQL {
				require.NoError(t, DB.Exec("ALTER TABLE subscription_plans MODIFY COLUMN price_amount double NOT NULL DEFAULT 0").Error)
				require.NoError(t, DB.Exec("ALTER TABLE tokens MODIFY COLUMN model_limits varchar(1024) NOT NULL DEFAULT ''").Error)
			}
			if test.dbType == common.DatabaseTypePostgreSQL {
				require.NoError(t, DB.Exec("ALTER TABLE subscription_plans ALTER COLUMN price_amount TYPE double precision USING price_amount::double precision").Error)
				require.NoError(t, DB.Exec("ALTER TABLE tokens ALTER COLUMN model_limits TYPE varchar(1024)").Error)
			}
			require.NoError(t, migrateDB())
			var saved Setup
			require.NoError(t, DB.First(&saved, setup.ID).Error)
			require.Equal(t, int64(123), saved.InitializedAt)
			require.False(t, DB.Migrator().HasColumn(&Setup{}, "version"))
			var savedPlan SubscriptionPlan
			require.NoError(t, DB.First(&savedPlan, plan.Id).Error)
			require.Equal(t, plan.PriceAmount, savedPlan.PriceAmount)
			require.NoError(t, migrateDB())
		})
	}
}
