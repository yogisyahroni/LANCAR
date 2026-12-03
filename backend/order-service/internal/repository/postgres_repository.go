package repository

import (
	"database/sql"
	"tembus/order-service/internal/domain"
)

type postgresRepo struct {
	db         *sql.DB // writer
	readDB     *sql.DB // reader
	configRepo domain.ConfigRepository
}

// PostgresRepo is the exported name for the concrete repository so callers
// outside this package (cmd/api bootstrap) can hold it in a struct field.
type PostgresRepo = postgresRepo

func NewPostgresRepository(db, readDB *sql.DB, configRepo domain.ConfigRepository) *postgresRepo {
	return &postgresRepo{
		db:         db,
		readDB:     readDB,
		configRepo: configRepo,
	}
}
