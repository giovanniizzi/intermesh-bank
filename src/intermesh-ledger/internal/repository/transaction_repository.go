package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"intermesh-ledger/internal/dto"
)

var (
	ErrInvalidTransactionReference = errors.New("invalid transaction reference")
	ErrTransactionNotFound         = errors.New("transaction reference not found")
	ErrTransactionConflict         = errors.New("transaction state or amount conflict")
	ErrSettlementRejected          = errors.New("settlement rejected; reservation restored")
	ErrTransactionCommitUnknown    = errors.New("transaction commit outcome unknown")
	ErrTransactionInfrastructure   = errors.New("transaction persistence failure")
)

func infrastructureError(operation string, cause error) error {
	if cause != nil {
		return fmt.Errorf("%w: %s: %w", ErrTransactionInfrastructure, operation, cause)
	}
	return fmt.Errorf("%w: %s", ErrTransactionInfrastructure, operation)
}

func requireOneRow(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return infrastructureError("expected exactly one affected row", err)
	}
	return nil
}

func (r *AccountRepository) CommitReferencedTransaction(ref dto.TransactionReference) (string, error) {
	if err := r.finalizeTransaction(ref, false); err != nil {
		return "", err
	}
	return ref.TransactionID, nil
}

func (r *AccountRepository) RollbackReferencedTransaction(ref dto.TransactionReference) error {
	return r.finalizeTransaction(ref, true)
}

func (r *AccountRepository) finalizeTransaction(ref dto.TransactionReference, restore bool) error {
	if !ref.Valid() {
		return ErrInvalidTransactionReference
	}
	tx, err := r.db.Begin()
	if err != nil {
		return infrastructureError("begin", err)
	}
	defer tx.Rollback()

	// Discover participants without a row lock, then acquire both account locks in
	// the same order used by admission. Recheck the participants under the row lock.
	var destination string
	err = tx.QueryRow(`SELECT destination_account_id FROM intermesh_transactions WHERE transaction_id=$1 AND source_account_id=$2`, ref.TransactionID, ref.AccountID).Scan(&destination)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransactionNotFound
	}
	if err != nil {
		return infrastructureError("read participants", err)
	}
	if err := lockAccounts(context.Background(), tx, ref.AccountID, destination); err != nil {
		return infrastructureError("lock accounts", err)
	}
	var status, lockedDestination string
	var matches, consistent bool
	err = tx.QueryRow(`SELECT t.status,t.destination_account_id,t.amount=$3 AND t.amount>0,
  t.source_account_id=r.source_account_id AND t.target_iban=r.target_iban AND t.amount=r.amount
  FROM intermesh_transactions t JOIN intermesh_transfer_requests r USING (transfer_request_id)
  WHERE t.transaction_id=$1 AND t.source_account_id=$2 FOR UPDATE OF t`, ref.TransactionID, ref.AccountID, ref.Amount).Scan(&status, &lockedDestination, &matches, &consistent)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrTransactionNotFound
	}
	if err != nil {
		return infrastructureError("lock transaction", err)
	}
	if status != "PENDING" || !matches || !consistent || destination != lockedDestination || destination == ref.AccountID {
		return ErrTransactionConflict
	}
	businessRejected := false
	if !restore {
		var name, submitted string
		var usable bool
		err = tx.QueryRow(`SELECT a.holder_name,r.beneficiary_name,
   a.iban=t.target_iban AND a.balance+a.frozen_balance+t.amount <= 9999999999999.99
   FROM intermesh_transactions t JOIN intermesh_transfer_requests r USING (transfer_request_id)
   JOIN intermesh_accounts a ON a.account_id=t.destination_account_id
   WHERE t.transaction_id=$1`, ref.TransactionID).Scan(&name, &submitted, &usable)
		if err != nil {
			return infrastructureError("validate settlement", err)
		}
		businessRejected = !usable || !dto.BeneficiaryMatches(submitted, name)
	}
	// Business rejection and compensation release only this reservation. They never
	// require a matching beneficiary and never touch the destination's balance.
	query := `UPDATE intermesh_accounts a SET frozen_balance=a.frozen_balance-t.amount
  FROM intermesh_transactions t WHERE a.account_id=$1 AND t.transaction_id=$2
  AND t.source_account_id=a.account_id AND t.status='PENDING' AND a.frozen_balance>=t.amount`
	nextStatus := "APPROVED"
	if restore || businessRejected {
		query = `UPDATE intermesh_accounts a SET balance=a.balance+t.amount,frozen_balance=a.frozen_balance-t.amount
   FROM intermesh_transactions t WHERE a.account_id=$1 AND t.transaction_id=$2
   AND t.source_account_id=a.account_id AND t.status='PENDING' AND a.frozen_balance>=t.amount`
		nextStatus = "FAILED"
	}
	result, err := tx.Exec(query, ref.AccountID, ref.TransactionID)
	if err != nil {
		return infrastructureError("update source", err)
	}
	if count, e := result.RowsAffected(); e == nil && count == 0 {
		return ErrTransactionConflict
	}
	if err := requireOneRow(result); err != nil {
		return err
	}
	if nextStatus == "APPROVED" {
		result, err = tx.Exec(`UPDATE intermesh_accounts a SET balance=a.balance+t.amount
   FROM intermesh_transactions t WHERE a.account_id=$1 AND t.transaction_id=$2
   AND t.destination_account_id=a.account_id AND t.status='PENDING'`, destination, ref.TransactionID)
		if err != nil {
			return infrastructureError("credit recipient", err)
		}
		if err := requireOneRow(result); err != nil {
			return err
		}
	}
	result, err = tx.Exec(`UPDATE intermesh_transactions SET status=$3,
  settled_at=CASE WHEN $3::varchar='APPROVED' THEN clock_timestamp() ELSE NULL END
  WHERE transaction_id=$1 AND source_account_id=$2 AND status='PENDING'`, ref.TransactionID, ref.AccountID, nextStatus)
	if err != nil {
		return infrastructureError("update status", err)
	}
	if err := requireOneRow(result); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		failure := infrastructureError("commit", err)
		if errors.Is(transferCommitError(err), ErrTransferCommitUnknown) {
			return fmt.Errorf("%w: %w", ErrTransactionCommitUnknown, failure)
		}
		return failure
	}
	if businessRejected {
		return ErrSettlementRejected
	}
	return nil
}
