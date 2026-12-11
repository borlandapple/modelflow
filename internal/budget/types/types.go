// Package types 定义 Budget 模块的领域类型。
package types

import "time"

// 预留状态，与 budget_reservations.status 的 CHECK 约束保持一致。
const (
	StatusReserved = "reserved"
	StatusSettled  = "settled"
	StatusReleased = "released"
	StatusExpired  = "expired"
)

// Account 是租户预算账户。
//
// 余额语义：
//
//	Available = CurrentBalance - ReservedAmount
//
// CurrentBalance 表示「剩余可用额度」（monthly_limit − 已确认消费）。
type Account struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	MonthlyLimit   float64   `json:"monthly_limit"`
	CurrentBalance float64   `json:"current_balance"`
	ReservedAmount float64   `json:"reserved_amount"`
	Available      float64   `json:"available"`
	Status         string    `json:"status"`
	PeriodStart    string    `json:"period_start"`
	PeriodEnd      *string   `json:"period_end,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Reservation 是一次调用的预算预留记录。
type Reservation struct {
	ID              string    `json:"id"`
	BudgetAccountID string    `json:"budget_account_id"`
	RequestID       string    `json:"request_id"`
	ReservedAmount  float64   `json:"reserved_amount"`
	SettledAmount   float64   `json:"settled_amount"`
	Status          string    `json:"status"`
	ExpiresAt       time.Time `json:"expires_at"`
	CreatedAt       time.Time `json:"created_at"`
}
