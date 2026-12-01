package model

import (
	"encoding/json"
	"strings"
)

type AccrualStatus int

const (
	AccrualUnknown AccrualStatus = iota
	AccrualRegistered
	AccrualInvalid
	AccrualProcessing
	AccrualProcessed
)

const (
	AccrualStatusUnknown    = "UNKNOWN"
	AccrualStatusRegistered = "REGISTERED"
	AccrualStatusProcessing = "PROCESSING"
	AccrualStatusInvalid    = "INVALID"
	AccrualStatusProcessed  = "PROCESSED"
)

type Accrual struct {
	Order  string        `json:"order"`
	Status AccrualStatus `json:"status"`
	Points *float64      `json:"accrual,omitempty"`
}

func (a AccrualStatus) String() string {
	switch a {
	case AccrualUnknown:
		return AccrualStatusUnknown
	case AccrualRegistered:
		return AccrualStatusRegistered
	case AccrualProcessing:
		return AccrualStatusProcessing
	case AccrualInvalid:
		return AccrualStatusInvalid
	case AccrualProcessed:
		return AccrualStatusProcessed
	default:
		return AccrualStatusUnknown
	}
}

func (a AccrualStatus) MarshalJSON() ([]byte, error) {
	return []byte(`"` + a.String() + `"`), nil
}

func (a *AccrualStatus) UnmarshalJSON(data []byte) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*a = ParseAccrualStatus(raw)
	return nil
}

func AccrualStatusToInt32(status AccrualStatus) int32 {
	switch strings.ToUpper(status.String()) {
	case AccrualStatusRegistered:
		return int32(AccrualRegistered)
	case AccrualStatusProcessing:
		return int32(AccrualProcessing)
	case AccrualStatusInvalid:
		return int32(AccrualInvalid)
	case AccrualStatusProcessed:
		return int32(AccrualProcessed)
	default:
		return int32(AccrualUnknown)
	}
}

func AccrualStatusToOrderStatus(status AccrualStatus) OrderStatus {
	switch status {
	case AccrualRegistered:
		return OrderNew
	case AccrualProcessing:
		return OrderProcessing
	case AccrualInvalid:
		return OrderInvalid
	case AccrualProcessed:
		return OrderProcessed
	case AccrualUnknown:
		return OrderUnknown
	default:
		return OrderUnknown
	}
}

func ParseAccrualStatus(status string) AccrualStatus {
	switch strings.ToUpper(status) {
	case AccrualStatusRegistered:
		return AccrualRegistered
	case AccrualStatusProcessing:
		return AccrualProcessing
	case AccrualStatusInvalid:
		return AccrualInvalid
	case AccrualStatusProcessed:
		return AccrualProcessed
	default:
		return AccrualUnknown
	}
}
