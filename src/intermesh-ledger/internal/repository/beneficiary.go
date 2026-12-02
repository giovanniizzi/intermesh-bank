package repository

import (
	"context"
	"database/sql"
	"errors"
	"intermesh-ledger/internal/dto"
	"sync"
	"time"
)

var ErrVerificationLimited = errors.New("beneficiary verification rate limited")

type verificationEntry struct {
	until time.Time
	count int
}
type verificationBudget struct {
	mu      sync.Mutex
	entries map[[2]string]verificationEntry
}

// Per Ledger instance, not a global multicluster limit. Bounded even under unique subjects.
func (b *verificationBudget) allow(identity dto.VerifiedTransferIdentity) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if b.entries == nil {
		b.entries = make(map[[2]string]verificationEntry)
	}
	for key, entry := range b.entries {
		if !now.Before(entry.until) {
			delete(b.entries, key)
		}
	}
	key := [2]string{identity.Issuer, identity.Subject}
	entry, found := b.entries[key]
	if !found {
		if len(b.entries) >= 4096 {
			return false
		}
		entry.until = now.Add(time.Minute)
	}
	if entry.count >= 20 {
		return false
	}
	entry.count++
	b.entries[key] = entry
	return true
}

func (r *AccountRepository) VerifyBeneficiary(ctx context.Context, identity dto.VerifiedTransferIdentity, intent dto.TransferIntent) (dto.BeneficiaryVerification, error) {
	if !identity.Valid() {
		return dto.BeneficiaryVerification{}, ErrTransferUnauthorized
	}
	if !intent.ValidBeneficiary() {
		return dto.BeneficiaryVerification{}, ErrInvalidTransferInput
	}
	var owner string
	if err := r.db.QueryRowContext(ctx, `SELECT user_id FROM intermesh_accounts WHERE account_id=$1`, intent.SourceAccountID).Scan(&owner); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return dto.BeneficiaryVerification{}, ErrTransferAccountNotFound
		}
		return dto.BeneficiaryVerification{}, admissionFailure("verification source", err)
	}
	if owner != identity.OwnerKey {
		return dto.BeneficiaryVerification{}, ErrTransferUnauthorized
	}
	if !r.verification.allow(identity) {
		return dto.BeneficiaryVerification{}, ErrVerificationLimited
	}
	var id, name string
	err := r.db.QueryRowContext(ctx, `SELECT account_id,holder_name FROM intermesh_accounts WHERE iban=$1`, intent.Destination).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && id == intent.SourceAccountID) {
		return dto.BeneficiaryVerification{Status: "UNAVAILABLE", Reason: "DESTINATION_UNAVAILABLE"}, nil
	}
	if err != nil {
		return dto.BeneficiaryVerification{}, admissionFailure("verify beneficiary", err)
	}
	status := "NO_MATCH"
	if dto.BeneficiaryMatches(intent.BeneficiaryName, name) {
		status = "MATCH"
	}
	return dto.BeneficiaryVerification{Status: status}, nil
}

// All money-changing paths acquire account rows in the same lexical order,
// before locking a financial transaction or inserting FK references.
func lockAccounts(ctx context.Context, tx *sql.Tx, source, destination string) error {
	ids := []string{source}
	if destination != "" && destination != source {
		ids = append(ids, destination)
		if ids[1] < ids[0] {
			ids[0], ids[1] = ids[1], ids[0]
		}
	}
	for _, id := range ids {
		var found string
		if err := tx.QueryRowContext(ctx, `SELECT account_id FROM intermesh_accounts WHERE account_id=$1 FOR UPDATE`, id).Scan(&found); err != nil {
			return err
		}
	}
	return nil
}
