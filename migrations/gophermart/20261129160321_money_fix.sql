-- +goose Up
ALTER TABLE order_accruals ALTER COLUMN accrual TYPE NUMERIC(15, 2);
ALTER TABLE order_withdrawals ALTER COLUMN sum TYPE NUMERIC(15, 2);

-- +goose Down
ALTER TABLE order_accruals ALTER COLUMN accrual TYPE REAL;
ALTER TABLE order_withdrawals ALTER COLUMN sum TYPE REAL;
