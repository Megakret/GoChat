package authservice

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type PostgresRepo struct {
	dbPool *sql.DB
}

func NewPostgresRepo(dbPool *sql.DB) *PostgresRepo {
	return &PostgresRepo{dbPool: dbPool}
}

const uniqueErrCode = "23505"

func (repo *PostgresRepo) RegisterUser(ctx context.Context, username string, passwordHash []byte) error {
	fail := func(err error) error {
		return fmt.Errorf("postgres.RegisterUser: %w", err)
	}
	_, err := repo.dbPool.ExecContext(ctx, `insert into users(username, password_hash) values ($1, $2)`, username, passwordHash)
	if err != nil {
		if err.(*pgconn.PgError).Code == uniqueErrCode {
			return fail(ErrUserAlreadyExists)
		}
		return fail(err)
	}
	return nil
}
func (repo *PostgresRepo) GetPasswordHash(ctx context.Context, username string) ([]byte, error) {
	fail := func(err error) error {
		return fmt.Errorf("postgres.GetPasswordHash: %w", err)
	}
	var passwordHash []byte
	err := repo.dbPool.QueryRowContext(ctx, `select password_hash from users where username=$1`, username).Scan(&passwordHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fail(ErrUserNotExists)
		}
		return nil, fail(err)
	}
	return passwordHash, nil
}
