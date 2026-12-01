package db

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

func NumericFromFloat(f float64) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	err := n.Scan(fmt.Sprintf("%.2f", f))
	return n, err
}

func FloatFromNumeric(n pgtype.Numeric) (*float64, error) {
	v, err := n.Float64Value()
	if err != nil {
		return nil, err
	}
	return &v.Float64, nil
}
