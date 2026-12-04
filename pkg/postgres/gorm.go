package postgres

import (
	"errors"
	"fmt"

	"goempty/pkg/log"

	pgdriver "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// New opens and configures a shared pool. GORM checks connectivity during open.
// The caller must invoke the returned cleanup after it stops using the pool.
func New(cfg Config) (*gorm.DB, func() error, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	handle, err := gorm.Open(pgdriver.Open(cfg.DSN), &gorm.Config{
		Logger: log.NewGORMLogger(logger.Warn),
	})
	if err != nil {
		// Driver initialization errors may echo the DSN.
		return nil, nil, errors.New("postgres: failed to open PostgreSQL")
	}

	pool, err := handle.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("postgres: access pool: %w", err)
	}
	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	pool.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	return handle, pool.Close, nil
}
