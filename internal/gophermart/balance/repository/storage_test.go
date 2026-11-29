package repository_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	repoErr "github.com/sinitsynes/ya_gophermart/internal/err/repository"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/model"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/repository"
	ordersModel "github.com/sinitsynes/ya_gophermart/internal/gophermart/orders/model"
	ordersRepo "github.com/sinitsynes/ya_gophermart/internal/gophermart/orders/repository"
	userRepo "github.com/sinitsynes/ya_gophermart/internal/gophermart/users/repository"
	"github.com/sinitsynes/ya_gophermart/internal/testutil"
)

var (
	pgCtr *postgres.PostgresContainer //nolint:gochecknoglobals
	pool  *pgxpool.Pool               //nolint:gochecknoglobals
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	newCtr, err := testutil.NewPostgresContainer(ctx, "gophermart")
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	pgCtr = newCtr
	dsn, err := testutil.ConnectionString(ctx, pgCtr)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}

	code := m.Run()
	_ = pgCtr.Terminate(ctx)
	os.Exit(code)
}

func createUser(t *testing.T) int32 {
	t.Helper()
	user, err := userRepo.NewStorage(pool).CreateUser(t.Context(), testutil.RandomString(10), testutil.RandomString(10))
	require.NoError(t, err)
	return user.ID
}

func seedAccrual(t *testing.T, userID int32, points float64) {
	t.Helper()
	orders := ordersRepo.NewStorage(pool)
	order, err := orders.CreateOrder(t.Context(), ordersModel.CreateOrder{
		UserID: userID,
		Number: testutil.RandomString(12),
		Status: ordersModel.OrderNew,
	})
	require.NoError(t, err)

	require.NoError(t, orders.UpdateOrdersAccrual(t.Context(), []ordersModel.UpdateOrder{{
		ID:      order.ID,
		Status:  ordersModel.OrderProcessed,
		Accrual: &points,
	}}))
}

func TestGetBalanceByUser(t *testing.T) { //nolint:paralleltest
	ctx := t.Context()
	repo := repository.NewStorage(pool)

	tests := []struct {
		name  string
		setup func(t *testing.T) int32
		want  model.Balance
	}{
		{
			name: "Empty",
			setup: func(t *testing.T) int32 { //nolint:gocritic
				return createUser(t)
			},
			want: model.Balance{Current: 0, Withdrawn: 0},
		},
		{
			name: "WithAccrualAndWithdrawal",
			setup: func(t *testing.T) int32 {
				userID := createUser(t)
				seedAccrual(t, userID, 100)
				require.NoError(t, repo.CreateWithdrawal(ctx, userID, "4561261212345632", 30))
				return userID
			},
			want: model.Balance{Current: 70, Withdrawn: 30},
		},
	}

	for _, test := range tests { //nolint:paralleltest
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() {
				require.NoError(t, pgCtr.Restore(context.Background()))
				pool.Reset()
			})

			userID := test.setup(t)
			got, err := repo.GetBalanceByUser(ctx, userID)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestCreateWithdrawal(t *testing.T) { //nolint:paralleltest
	ctx := t.Context()
	repo := repository.NewStorage(pool)

	tests := []struct {
		name    string
		setup   func(t *testing.T) (userID int32, order string, sum float64)
		want    model.Withdrawal
		wantErr error
	}{
		{
			name: "OK",
			setup: func(t *testing.T) (int32, string, float64) {
				userID := createUser(t)
				seedAccrual(t, userID, 100)
				return userID, "4561261212345632", 15.5
			},
			want: model.Withdrawal{
				Order: "4561261212345632",
				Sum:   15.5,
			},
		},
		{
			name: "InsufficientFunds",
			setup: func(t *testing.T) (int32, string, float64) {
				userID := createUser(t)
				seedAccrual(t, userID, 10)
				return userID, "4561261212345632", 40
			},
			wantErr: repository.ErrInsufficientFunds,
		},
	}

	for _, test := range tests { //nolint:paralleltest
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() {
				require.NoError(t, pgCtr.Restore(context.Background()))
				pool.Reset()
			})

			userID, order, sum := test.setup(t)
			err := repo.CreateWithdrawal(ctx, userID, order, sum)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)

			list, err := repo.GetWithdrawalsByUser(ctx, userID)
			require.NoError(t, err)
			require.Len(t, list, 1)
			assert.InDelta(t, test.want.Order, list[0].Order, 0.001)
			assert.InDelta(t, test.want.Sum, list[0].Sum, 0.001)
			assert.False(t, list[0].ProcessedAt.IsZero())
		})
	}
}

func TestGetWithdrawalsByUser(t *testing.T) { //nolint:paralleltest
	ctx := t.Context()
	repo := repository.NewStorage(pool)

	tests := []struct {
		name    string
		setup   func(t *testing.T) int32
		wantLen int
		wantErr error
		check   func(t *testing.T, got []model.Withdrawal)
	}{
		{
			name: "NotFound",
			setup: func(t *testing.T) int32 { //nolint:gocritic
				return createUser(t)
			},
			wantErr: repoErr.ErrNotFound,
		},
		{
			name: "OrderedByProcessedAtDesc",
			setup: func(t *testing.T) int32 {
				userID := createUser(t)
				seedAccrual(t, userID, 100)
				require.NoError(t, repo.CreateWithdrawal(ctx, userID, "4561261212345632", 10))
				require.NoError(t, repo.CreateWithdrawal(ctx, userID, "4561261212345640", 20))
				return userID
			},
			wantLen: 2,
			check: func(t *testing.T, got []model.Withdrawal) {
				t.Helper()
				assert.False(t, got[0].ProcessedAt.Before(got[1].ProcessedAt))
			},
		},
	}

	for _, test := range tests { //nolint:paralleltest
		t.Run(test.name, func(t *testing.T) {
			t.Cleanup(func() {
				require.NoError(t, pgCtr.Restore(context.Background()))
				pool.Reset()
			})

			userID := test.setup(t)
			got, err := repo.GetWithdrawalsByUser(ctx, userID)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, test.wantLen)
			if test.check != nil {
				test.check(t, got)
			}
		})
	}
}
