package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sinitsynes/ya_gophermart/internal/infra/db"

	repoErr "github.com/sinitsynes/ya_gophermart/internal/err/repository"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/model"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/repository/sqlc"
)

var ErrInsufficientFunds = errors.New("insufficient funds")

type Storage struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
}

func NewStorage(pool *pgxpool.Pool) *Storage {
	return &Storage{
		pool:    pool,
		queries: sqlc.New(pool),
	}
}

func (s *Storage) GetBalanceByUser(ctx context.Context, userID int32) (model.Balance, error) {
	row, err := s.queries.GetBalanceByUser(ctx, userID)
	if err != nil {
		return model.Balance{}, mapError(err)
	}
	current, err := db.FloatFromNumeric(row.Current)
	if err != nil {
		return model.Balance{}, mapError(err)
	}
	withdrawn, err := db.FloatFromNumeric(row.Withdrawn)
	if err != nil {
		return model.Balance{}, mapError(err)
	}
	return model.Balance{
		Current:   *current,
		Withdrawn: *withdrawn,
	}, nil
}

func (s *Storage) GetWithdrawalsByUser(ctx context.Context, userID int32) ([]model.Withdrawal, error) {
	rows, err := s.queries.GetWithdrawalsByUser(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}
	if len(rows) == 0 {
		return nil, repoErr.ErrNotFound
	}
	result := make([]model.Withdrawal, len(rows))

	for i, row := range rows {
		sum, floatErr := db.FloatFromNumeric(row.Sum)
		if floatErr != nil {
			return nil, mapError(floatErr)
		}
		result[i] = model.Withdrawal{
			Order:       row.Number,
			Sum:         *sum,
			ProcessedAt: row.ProcessedAt,
		}
	}
	return result, nil
}

func (s *Storage) CreateWithdrawal(ctx context.Context, userID int32, order string, sum float64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return mapError(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	q := sqlc.New(tx)
	err = q.LockUserBalance(ctx, strconv.Itoa(int(userID)))
	if err != nil {
		return mapError(err)
	}
	current, err := q.GetBalanceByUser(ctx, userID)
	if err != nil {
		return mapError(err)
	}
	balance, err := current.Current.Float64Value()
	if err != nil {
		return err
	}
	sumNumeric, err := db.NumericFromFloat(sum)
	if err != nil {
		return err
	}
	if !balance.Valid || balance.Float64 < sum {
		return ErrInsufficientFunds
	}
	err = q.CreateWithdrawal(ctx, sqlc.CreateWithdrawalParams{UserID: userID, Number: order, Sum: sumNumeric})
	if err != nil {
		return mapError(err)
	}
	return tx.Commit(ctx)
}
