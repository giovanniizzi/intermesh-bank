package repository

import (
	"database/sql"
	"fmt"
	"intermesh-ledger/internal/dto"
	"intermesh-ledger/internal/iban"
)

type AccountRepository struct {
	db           *sql.DB
	verification verificationBudget
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{db: db}
}

func (r *AccountRepository) CreateAccount(payload dto.AccountCreationPayloadDTO) (dto.AccountDTO, error) {
	var nextSerial int64
	var account dto.AccountDTO

	err := r.db.QueryRow("SELECT NEXTVAL('intermesh_account_seq')").Scan(&nextSerial)
	if err != nil {
		return account, err
	}

	accountID := fmt.Sprintf("ACC-%d", nextSerial)
	accountIBAN, err := iban.Generate("IT", nextSerial)
	if err != nil {
		return account, err
	}

	query := `
		INSERT INTO intermesh_accounts (account_id, user_id, iban, holder_name, balance, frozen_balance) 
		VALUES ($1, $2, $3, $4, $5, 0.00)
	`
	_, err = r.db.Exec(query, accountID, payload.UserID, accountIBAN, payload.HolderName, payload.InitialDeposit)
	if err != nil {
		return account, err
	}

	account = dto.AccountDTO{
		AccountID:     accountID,
		UserID:        payload.UserID,
		IBAN:          accountIBAN,
		HolderName:    payload.HolderName,
		Balance:       payload.InitialDeposit.Float64(),
		FrozenBalance: 0.00,
	}
	return account, nil
}

func (r *AccountRepository) GetBalance(accountID string) (dto.AccountDTO, error) {
	var account dto.AccountDTO
	query := `SELECT account_id, user_id, iban, holder_name, balance, frozen_balance FROM intermesh_accounts WHERE account_id = $1`
	err := r.db.QueryRow(query, accountID).Scan(&account.AccountID, &account.UserID, &account.IBAN, &account.HolderName, &account.Balance, &account.FrozenBalance)
	return account, err
}

func (r *AccountRepository) GetHistory(accountID string) ([]dto.TransactionHistoryDTO, error) {
	rows, err := r.db.Query(`SELECT transaction_id,counterparty_iban,amount,status,event_time::text,description,direction,settled_at::text FROM (
        SELECT t.transaction_id,t.target_iban AS counterparty_iban,t.amount,t.status,t.timestamp AS event_time,r.description,'OUTGOING' AS direction,t.settled_at
        FROM intermesh_transactions t JOIN intermesh_transfer_requests r USING (transfer_request_id)
        WHERE t.source_account_id=$1
        UNION ALL
        SELECT t.transaction_id,a.iban,t.amount,t.status,t.settled_at,r.description,'INCOMING',t.settled_at
        FROM intermesh_transactions t JOIN intermesh_transfer_requests r USING (transfer_request_id)
        JOIN intermesh_accounts a ON a.account_id=t.source_account_id
        WHERE t.destination_account_id=$1 AND t.status='APPROVED'
        ) history ORDER BY event_time DESC,transaction_id DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]dto.TransactionHistoryDTO, 0)
	for rows.Next() {
		var tx dto.TransactionHistoryDTO
		if err := rows.Scan(&tx.TransactionID, &tx.CounterpartyIBAN, &tx.Amount, &tx.Status, &tx.Timestamp, &tx.Description, &tx.Direction, &tx.SettledAt); err != nil {
			return nil, err
		}
		history = append(history, tx)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return history, nil
}

func (r *AccountRepository) GetUserAccounts(userID string) ([]dto.AccountDTO, error) {
	// Select all required columns.
	query := `
        SELECT account_id, user_id, iban, holder_name, balance, frozen_balance 
        FROM intermesh_accounts 
        WHERE user_id = $1`

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []dto.AccountDTO
	for rows.Next() {
		var account dto.AccountDTO
		err := rows.Scan(
			&account.AccountID,
			&account.UserID,
			&account.IBAN,
			&account.HolderName,
			&account.Balance,
			&account.FrozenBalance,
		)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return accounts, nil
}
