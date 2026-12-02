package dto

type AccountDTO struct {
	AccountID     string  `json:"account_id"`
	UserID        string  `json:"user_id"`
	IBAN          string  `json:"iban"`
	HolderName    string  `json:"holder_name"`
	Balance       float64 `json:"balance"`
	FrozenBalance float64 `json:"frozen_balance"`
}

type AccountCreationPayloadDTO struct {
	UserID         string `json:"user_id"`
	HolderName     string `json:"holder_name"`
	InitialDeposit Amount `json:"initial_deposit"`
}

type TransactionHistoryDTO struct {
	SettledAt        *string `json:"settled_at"`
	TransactionID    string  `json:"transaction_id"`
	CounterpartyIBAN string  `json:"counterparty_iban"`
	Direction        string  `json:"direction"`
	Description      string  `json:"description"`
	Amount           float64 `json:"amount"`
	Status           string  `json:"status"`
	Timestamp        string  `json:"timestamp"`
}
