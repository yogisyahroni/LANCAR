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

func NewPostgresRepository(db, readDB *sql.DB, configRepo domain.ConfigRepository) *postgresRepo {
	return &postgresRepo{
		db:         db,
		readDB:     readDB,
		configRepo: configRepo,
	}
}
