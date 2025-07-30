package authservice

import (
	"context"
	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresRepo struct {
	dbPool *sql.DB
}

func NewPostgresRepo(dbPool *sql.DB) *PostgresRepo {
	return &PostgresRepo{dbPool: dbPool}
}
func (repo *PostgresRepo) RegisterUser(ctx context.Context, username string, passwordHash []byte) error {
	panic("not implemented")
}
func (repo *PostgresRepo) GetPasswordHash(ctx context.Context, username string) ([]byte, error) {
	panic("not implemented")
}
