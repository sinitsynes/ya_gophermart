package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/sinitsynes/ya_gophermart/config"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/model"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/balance/service"
	"github.com/sinitsynes/ya_gophermart/pkg/validation"
)

type Controller interface {
	CreateWithdrawal(ctx context.Context, userID int32, order string, sum float64) error
	GetBalanceByUser(ctx context.Context, userID int32) (model.Balance, error)
	GetWithdrawalsByUser(ctx context.Context, userID int32) ([]model.Withdrawal, error)
}

type Handler struct {
	c      Controller
	logger *slog.Logger
}

func NewHandler(c Controller, logger *slog.Logger) *Handler {
	return &Handler{c: c, logger: logger}
}

func (h *Handler) CreateWithdrawal(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	input := new(model.Withdrawal)
	if errUnmarshal := json.Unmarshal(bodyBytes, input); errUnmarshal != nil {
		http.Error(w, "Ошибка декодирования запроса", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	currentUserID, ok := ctx.Value(config.UserIDKey).(int32)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if !validation.LuhnChecksum(input.Order) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}

	if createrErr := h.c.CreateWithdrawal(ctx, currentUserID, input.Order, input.Sum); createrErr != nil {
		switch {
		case errors.Is(createrErr, service.ErrInsufficientFunds):
			http.Error(w, "Недостаточно средств", http.StatusPaymentRequired)
		default:
			http.Error(w, "Ошибка создания списания", http.StatusInternalServerError)
		}
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) GetBalanceByUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID, ok := ctx.Value(config.UserIDKey).(int32)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	balance, err := h.c.GetBalanceByUser(ctx, currentUserID)
	if err != nil {
		http.Error(w, "Ошибка получения баланса", http.StatusInternalServerError)
		return
	}

	res, err := json.Marshal(balance)
	if err != nil {
		http.Error(w, "Ошибка кодирования ответа", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write((res)) //nolint:errcheck,gosec
}

func (h *Handler) GetWithdrawalsByUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	currentUserID, ok := ctx.Value(config.UserIDKey).(int32)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	withdrawals, err := h.c.GetWithdrawalsByUser(ctx, currentUserID)
	if err != nil {
		if errors.Is(err, service.ErrNoWithdrawals) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Error(w, "Ошибка получения списаний", http.StatusInternalServerError)
		return
	}
	res, err := json.Marshal(withdrawals)
	if err != nil {
		http.Error(w, "Ошибка кодирования ответа", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write((res)) //nolint:errcheck,gosec
}
