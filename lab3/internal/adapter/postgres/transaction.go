package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/andres1m/architectual-design-4/lab3/internal/adapter/postgres/sqlc"
)

type txKey struct{}

var (
	ErrTransactionRequired = errors.New("transaction required")
	ErrNestedTransaction   = errors.New("nested transaction")
)

type Store struct {
	db      *sql.DB
	queries *sqlc.Queries
}

func New(db *sql.DB) *Store { return &Store{db: db, queries: sqlc.New(db)} }

func (s *Store) WithinTransaction(ctx context.Context, fn func(context.Context) error) error {
	if ctx.Value(txKey{}) != nil {
		return ErrNestedTransaction
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) txQueries(ctx context.Context) (*sqlc.Queries, error) {
	tx, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok {
		return nil, ErrTransactionRequired
	}
	return s.queries.WithTx(tx), nil
}
