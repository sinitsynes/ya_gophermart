package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/sinitsynes/ya_gophermart/internal/gophermart/users/model"
	"github.com/sinitsynes/ya_gophermart/internal/gophermart/users/service"
)

type UserController interface {
	CreateUser(context.Context, model.UserInput) (model.User, error)
	Login(context.Context, string, string) (string, error)
}

type Handler struct {
	userController UserController
	logger         *slog.Logger
}

func NewHandler(userController UserController, logger *slog.Logger) *Handler {
	return &Handler{
		userController: userController,
		logger:         logger,
	}
}

func (h *Handler) RegisterUser(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	input := new(model.UserInput)
	if errUnmarshal := json.Unmarshal(bodyBytes, input); errUnmarshal != nil {
		http.Error(w, "Ошибка декодирования запроса", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	_, createErr := h.userController.CreateUser(ctx, *input)
	if createErr != nil {
		switch {
		case errors.Is(createErr, service.ErrUserAlreadyExists):
			http.Error(w, "Логин уже занят", http.StatusConflict)
			return
		case errors.Is(createErr, service.ErrPasswordTooLong):
			http.Error(w, "Пароль слишком длинный", http.StatusBadRequest)
			return
		}
		h.logger.ErrorContext(ctx, "register error", "err", createErr)
		http.Error(w, "Ошибка регистрации", http.StatusInternalServerError)
		return
	}
	token, authErr := h.userController.Login(ctx, input.Login, input.Password)
	if authErr != nil {
		switch {
		case errors.Is(authErr, service.ErrInvalidPassword):
			http.Error(w, "Неверные учетные данные", http.StatusUnauthorized)
		default:
			h.logger.ErrorContext(ctx, "auth error", "err", authErr)
			http.Error(w, "Ошибка аутентификации", http.StatusUnauthorized)
		}
		return
	}
	w.Header().Set("Authorization", "Bearer "+token)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "Ошибка чтения тела запроса", http.StatusBadRequest)
		return
	}
	input := new(model.UserInput)
	if errUnmarshal := json.Unmarshal(bodyBytes, input); errUnmarshal != nil {
		http.Error(w, "Ошибка декодирования запроса", http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	token, authErr := h.userController.Login(ctx, input.Login, input.Password)
	if authErr != nil {
		switch {
		case errors.Is(authErr, service.ErrInvalidPassword):
			http.Error(w, "Неверные учетные данные", http.StatusUnauthorized)
		default:
			h.logger.ErrorContext(ctx, "auth error", "err", authErr)
			http.Error(w, "Ошибка аутентификации", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Authorization", "Bearer "+token)
	w.WriteHeader(http.StatusOK)
}
