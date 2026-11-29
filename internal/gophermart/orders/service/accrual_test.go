package service_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/sinitsynes/ya_gophermart/internal/gophermart/orders/model"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/orders/service"
)

type mockAccrualRepo struct {
	mu      sync.Mutex
	updates [][]model.UpdateOrder
}

func (m *mockAccrualRepo) UpdateOrdersAccrual(_ context.Context, updates []model.UpdateOrder) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := append([]model.UpdateOrder(nil), updates...)
	m.updates = append(m.updates, cp)
	return nil
}

func (m *mockAccrualRepo) GetPendingOrders(_ context.Context) ([]model.Order, error) {
	return nil, nil
}

func (m *mockAccrualRepo) allUpdates() []model.UpdateOrder {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []model.UpdateOrder
	for _, batch := range m.updates {
		out = append(out, batch...)
	}
	return out
}

func TestAccrualService(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name        string
		orderID     int32
		orderNumber string
		handler     func(t *testing.T, calls *atomic.Int32) http.HandlerFunc
		want        model.UpdateOrder
		minCalls    int32
		waitFor     time.Duration
	}{
		{
			name:        "Processed",
			orderID:     7,
			orderNumber: "4561261212345631",
			handler: func(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
				t.Helper()
				points := float64(42.5)
				return func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					assert.Equal(t, "/api/orders/4561261212345631", r.URL.Path)
					w.Header().Set("Content-Type", "application/json")
					data, err := json.Marshal(model.Accrual{
						Order:  "4561261212345631",
						Status: model.AccrualProcessed,
						Points: &points,
					})
					assert.NoError(t, err)
					_, _ = w.Write(data)
				}
			},
			want: model.UpdateOrder{
				ID:      7,
				Number:  "4561261212345631",
				Status:  model.OrderProcessed,
				Accrual: new(float64(42.5)),
			},
			minCalls: 1,
			waitFor:  3 * time.Second,
		},
		{
			name:        "RetriesAfterRateLimit",
			orderID:     1,
			orderNumber: "1",
			handler: func(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
				t.Helper()
				return func(w http.ResponseWriter, _ *http.Request) {
					n := calls.Add(1)
					if n == 1 {
						w.Header().Set("Retry-After", "0")
						w.WriteHeader(http.StatusTooManyRequests)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					data, err := json.Marshal(model.Accrual{
						Order:  "1",
						Status: model.AccrualInvalid,
					})
					assert.NoError(t, err)
					_, _ = w.Write(data)
				}
			},
			want: model.UpdateOrder{
				ID:     1,
				Number: "1",
				Status: model.OrderInvalid,
			},
			minCalls: 2,
			waitFor:  3 * time.Second,
		},
		{
			name:        "RetriesAfterNoContent",
			orderID:     2,
			orderNumber: "2",
			handler: func(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
				t.Helper()
				points := float64(10)
				return func(w http.ResponseWriter, _ *http.Request) {
					n := calls.Add(1)
					if n == 1 {
						w.WriteHeader(http.StatusNoContent)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					data, err := json.Marshal(model.Accrual{
						Order:  "2",
						Status: model.AccrualProcessed,
						Points: &points,
					})
					assert.NoError(t, err)
					_, _ = w.Write(data)
				}
			},
			want: model.UpdateOrder{
				ID:      2,
				Number:  "2",
				Status:  model.OrderProcessed,
				Accrual: new(float64(10.0)),
			},
			minCalls: 2,
			waitFor:  5 * time.Second,
		},
		{
			name:        "RetriesAfterUnexpectedStatus",
			orderID:     3,
			orderNumber: "3",
			handler: func(t *testing.T, calls *atomic.Int32) http.HandlerFunc {
				t.Helper()
				return func(w http.ResponseWriter, _ *http.Request) {
					n := calls.Add(1)
					if n == 1 {
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					data, err := json.Marshal(model.Accrual{
						Order:  "3",
						Status: model.AccrualInvalid,
					})
					assert.NoError(t, err)
					_, _ = w.Write(data)
				}
			},
			want: model.UpdateOrder{
				ID:     3,
				Number: "3",
				Status: model.OrderInvalid,
			},
			minCalls: 2,
			waitFor:  5 * time.Second,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			repo := &mockAccrualRepo{}
			srv := httptest.NewServer(test.handler(t, &calls))
			t.Cleanup(srv.Close)

			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)

			a := service.NewAccrualService(repo, srv.URL, logger)
			a.Start(ctx)
			a.EnqueueOrder(ctx, test.orderID, test.orderNumber)

			require.Eventually(t, func() bool {
				return len(repo.allUpdates()) > 0
			}, test.waitFor, 50*time.Millisecond)

			assert.GreaterOrEqual(t, calls.Load(), test.minCalls)
			updates := repo.allUpdates()
			require.Len(t, updates, 1)
			assert.Equal(t, test.want.ID, updates[0].ID)
			assert.Equal(t, test.want.Number, updates[0].Number)
			assert.Equal(t, test.want.Status, updates[0].Status)
			if test.want.Accrual == nil {
				assert.Nil(t, updates[0].Accrual)
				return
			}
			require.NotNil(t, updates[0].Accrual)
			assert.InDelta(t, *test.want.Accrual, *updates[0].Accrual, 0.001)
		})
	}
}
