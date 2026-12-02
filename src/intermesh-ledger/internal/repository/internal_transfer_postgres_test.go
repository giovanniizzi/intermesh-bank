package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"intermesh-ledger/internal/dto"
	"os"
	"sync"
	"testing"
)

func internalAccounts(t *testing.T) (*AccountRepository, *sql.DB) {
	r, db := postgresRepository(t)
	execTestSQL(t, db, `INSERT INTO intermesh_accounts(account_id,user_id,iban,holder_name,balance) VALUES
 ('A','synthetic-user','IT5400003003','Alice',100),('B','synthetic-user','IT7900001001','Bob',100)`)
	return r, db
}
func internalIntent(t *testing.T, n int, reverse bool) dto.TransferIntent {
	intent := admissionIntent(t, n)
	intent.SourceAccountID = "A"
	intent.Destination = "IT7900001001"
	intent.BeneficiaryName = "Bob"
	intent.Description = "Shared reference"
	intent.Amount = exactAmount(t, "0.01")
	if reverse {
		intent.SourceAccountID = "B"
		intent.Destination = "IT5400003003"
		intent.BeneficiaryName = "Alice"
	}
	return intent
}
func internalFreeze(t *testing.T, r *AccountRepository, n int, reverse bool) (dto.TransferIntent, dto.TransactionReference) {
	intent := internalIntent(t, n, reverse)
	result := admit(t, r, intent)
	return intent, dto.TransactionReference{TransactionID: result.TransactionID, AccountID: intent.SourceAccountID, Amount: intent.Amount}
}
func TestPostgresInternalSettlementAndHistory(t *testing.T) {
	r, db := internalAccounts(t)
	intent, ref := internalFreeze(t, r, 1, false)
	assertBalances(t, db, "A", "99.99", "0.01")
	assertBalances(t, db, "B", "100.00", "0.00")
	incoming, err := r.GetHistory("B")
	if err != nil || len(incoming) != 0 {
		t.Fatal("pending incoming exposed", incoming, err)
	}
	if _, err := r.CommitReferencedTransaction(ref); err != nil {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "99.99", "0.00")
	assertBalances(t, db, "B", "100.01", "0.00")
	for _, id := range []string{"A", "B"} {
		rows, err := r.GetHistory(id)
		if err != nil || len(rows) != 1 {
			t.Fatal(rows, err)
		}
		row := rows[0]
		direction, counterparty := "OUTGOING", "IT7900001001"
		if id == "B" {
			direction, counterparty = "INCOMING", "IT5400003003"
		}
		if row.TransactionID != ref.TransactionID || row.Direction != direction || row.CounterpartyIBAN != counterparty || row.Description != intent.Description || row.Status != "APPROVED" || row.Amount != 0.01 || row.Timestamp == "" {
			t.Fatalf("history: %+v", row)
		}
	}
	// Same-user different accounts are permitted, while a replay performs no writes.
	snapshot := admissionSnapshot(t, db)
	replay, err := r.AdmitTransfer(context.Background(), admissionIdentity(), intent)
	if err != nil || replay.NewTransactionCreated || replay.TransactionState != "APPROVED" {
		t.Fatal(replay, err)
	}
	assertAdmissionUnchanged(t, db, snapshot)
}
func TestPostgresBeneficiaryBusinessFailures(t *testing.T) {
	for _, mode := range []string{"missing", "mismatch", "self", "renamed after freeze", "IBAN changed after freeze", "capacity"} {
		t.Run(mode, func(t *testing.T) {
			r, db := internalAccounts(t)
			intent := internalIntent(t, 1, false)
			switch mode {
			case "missing":
				intent.Destination = "DE1100002002"
			case "mismatch":
				intent.BeneficiaryName = "Wrong"
			case "self":
				intent.Destination = "IT5400003003"
				intent.BeneficiaryName = "Alice"
			}
			result, err := r.AdmitTransfer(context.Background(), admissionIdentity(), intent)
			if mode == "missing" || mode == "mismatch" || mode == "self" {
				var rejected *AdmissionRejectedError
				if !errors.As(err, &rejected) || result.TransactionID != "" {
					t.Fatal(result, err)
				}
				assertBalances(t, db, "A", "100.00", "0.00")
				assertBalances(t, db, "B", "100.00", "0.00")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "renamed after freeze":
				execTestSQL(t, db, `UPDATE intermesh_accounts SET holder_name='Changed' WHERE account_id='B'`)
			case "IBAN changed after freeze":
				execTestSQL(t, db, `UPDATE intermesh_accounts SET iban='DE1100002002' WHERE account_id='B'`)
			case "capacity":
				execTestSQL(t, db, `UPDATE intermesh_accounts SET balance=9999999999999.99 WHERE account_id='B'`)
			}
			ref := dto.TransactionReference{TransactionID: result.TransactionID, AccountID: "A", Amount: intent.Amount}
			if _, err := r.CommitReferencedTransaction(ref); !errors.Is(err, ErrSettlementRejected) {
				t.Fatal(err)
			}
			assertBalances(t, db, "A", "100.00", "0.00")
			assertStatus(t, db, ref, "FAILED")
			if err := r.RollbackReferencedTransaction(ref); !errors.Is(err, ErrTransactionConflict) {
				t.Fatal("duplicate restoration", err)
			}
			if rows, err := r.GetHistory("B"); err != nil || len(rows) != 0 {
				t.Fatal("failed incoming exposed", rows, err)
			}
		})
	}
}
func TestPostgresOppositeDirectionAndDuplicateCredits(t *testing.T) {
	for attempt := 0; attempt < 8; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			r, db := internalAccounts(t)
			other := NewAccountRepository(db)
			refs := make([]dto.TransactionReference, 2)
			start := make(chan struct{})
			errs := make(chan error, 2)
			var wg sync.WaitGroup
			// Opposite-direction admissions, each through a distinct Ledger instance.
			for i, repo := range []*AccountRepository{r, other} {
				wg.Add(1)
				go func(i int, repo *AccountRepository) {
					defer wg.Done()
					<-start
					intent := internalIntent(t, i+1, i == 1)
					result, err := repo.AdmitTransfer(context.Background(), admissionIdentity(), intent)
					refs[i] = dto.TransactionReference{TransactionID: result.TransactionID, AccountID: intent.SourceAccountID, Amount: intent.Amount}
					errs <- err
				}(i, repo)
			}
			close(start)
			wg.Wait()
			close(errs)
			for err := range errs {
				if err != nil {
					t.Fatal(err)
				}
			}
			start = make(chan struct{})
			errs = make(chan error, 16)
			for i := 0; i < 16; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					<-start
					_, err := other.CommitReferencedTransaction(refs[i%2])
					errs <- err
				}(i)
			}
			close(start)
			wg.Wait()
			close(errs)
			wins := 0
			for err := range errs {
				if err == nil {
					wins++
				} else if !errors.Is(err, ErrTransactionConflict) {
					t.Fatal(err)
				}
			}
			if wins != 2 {
				t.Fatalf("expected exactly two credits, got %d", wins)
			}
			assertBalances(t, db, "A", "100.00", "0.00")
			assertBalances(t, db, "B", "100.00", "0.00")
			var approved int
			if err := db.QueryRow(`SELECT count(*) FROM intermesh_transactions WHERE status='APPROVED'`).Scan(&approved); err != nil || approved != 2 {
				t.Fatal(approved, err)
			}
		})
	}
}
func TestPostgresSettlementFailureInjection(t *testing.T) {
	for _, point := range []string{"source", "recipient", "status"} {
		t.Run(point, func(t *testing.T) {
			r, db := internalAccounts(t)
			_, ref := internalFreeze(t, r, 1, false)
			table, condition := "intermesh_accounts", "NEW.account_id='A'"
			if point == "recipient" {
				condition = "NEW.account_id='B'"
			}
			if point == "status" {
				table = "intermesh_transactions"
				condition = "true"
			}
			execTestSQL(t, db, `CREATE FUNCTION fail_settlement() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF `+condition+` THEN RAISE EXCEPTION 'synthetic'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_settlement BEFORE UPDATE ON `+table+` FOR EACH ROW EXECUTE FUNCTION fail_settlement()`)
			if _, err := r.CommitReferencedTransaction(ref); !errors.Is(err, ErrTransactionInfrastructure) {
				t.Fatal(err)
			}
			assertBalances(t, db, "A", "99.99", "0.01")
			assertBalances(t, db, "B", "100.00", "0.00")
			assertStatus(t, db, ref, "PENDING")
			execTestSQL(t, db, `DROP TRIGGER fail_settlement ON `+table)
			if err := r.RollbackReferencedTransaction(ref); err != nil {
				t.Fatal(err)
			}
			assertBalances(t, db, "A", "100.00", "0.00")
			assertBalances(t, db, "B", "100.00", "0.00")
			assertStatus(t, db, ref, "FAILED")
		})
	}
}
func TestPostgresRecipientZeroRowUpdateRollsBackSettlement(t *testing.T) {
	r, db := internalAccounts(t)
	_, ref := internalFreeze(t, r, 1, false)
	assertBalances(t, db, "A", "99.99", "0.01")
	assertBalances(t, db, "B", "100.00", "0.00")
	assertStatus(t, db, ref, "PENDING")

	execTestSQL(t, db, `CREATE FUNCTION suppress_recipient_update() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
 CREATE TRIGGER suppress_recipient_update BEFORE UPDATE ON intermesh_accounts
 FOR EACH ROW WHEN (OLD.account_id='B') EXECUTE FUNCTION suppress_recipient_update()`)
	t.Cleanup(func() {
		if _, err := db.Exec(`DROP TRIGGER suppress_recipient_update ON intermesh_accounts;
 DROP FUNCTION suppress_recipient_update()`); err != nil {
			t.Errorf("remove recipient-update trigger: %v", err)
			return
		}
		var remaining int
		if err := db.QueryRow(`SELECT count(*) FROM pg_trigger
 WHERE tgrelid='intermesh_accounts'::regclass AND tgname='suppress_recipient_update'`).Scan(&remaining); err != nil || remaining != 0 {
			t.Errorf("recipient-update trigger cleanup: remaining=%d err=%v", remaining, err)
		}
	})

	if id, err := r.CommitReferencedTransaction(ref); id != "" || !errors.Is(err, ErrTransactionInfrastructure) {
		t.Fatalf("expected unacknowledged settlement with persistence failure, got id=%q err=%v", id, err)
	}
	assertBalances(t, db, "A", "99.99", "0.01")
	assertBalances(t, db, "B", "100.00", "0.00")
	assertStatus(t, db, ref, "PENDING")
	if rows, err := r.GetHistory("B"); err != nil || len(rows) != 0 {
		t.Fatalf("unsettled incoming history exposed: rows=%+v err=%v", rows, err)
	}
}

func TestPostgresVerificationBudgetAndIdentity(t *testing.T) {
	r, db := internalAccounts(t)
	intent := internalIntent(t, 1, false)
	forged := admissionIdentity()
	forged.OwnerKey = "another-owner"
	if _, err := r.VerifyBeneficiary(context.Background(), forged, intent); !errors.Is(err, ErrTransferUnauthorized) {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		result, err := r.VerifyBeneficiary(context.Background(), admissionIdentity(), intent)
		if err != nil || result.Status != "MATCH" {
			t.Fatal(result, err)
		}
	}
	if _, err := r.VerifyBeneficiary(context.Background(), admissionIdentity(), intent); !errors.Is(err, ErrVerificationLimited) {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "100.00", "0.00")
	assertBalances(t, db, "B", "100.00", "0.00")
}

func TestPostgresLostSettlementAcknowledgmentDoesNotDuplicateCredit(t *testing.T) {
	r, db := internalAccounts(t)
	intent, ref := internalFreeze(t, r, 1, false)
	var schema string
	if err := db.QueryRow(`SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	connector, err := pq.NewConnector(fmt.Sprintf("host=%s port=55432 user=fin02_test dbname=postgres sslmode=disable search_path=%s", os.Getenv("INTERMESH_TEST_POSTGRES_SOCKET_DIR"), schema))
	if err != nil {
		t.Fatal(err)
	}
	lost := sql.OpenDB(lostAdmissionCommitConnector{connector})
	defer lost.Close()
	if _, err := NewAccountRepository(lost).CommitReferencedTransaction(ref); !errors.Is(err, ErrTransactionCommitUnknown) || !errors.Is(err, ErrTransactionInfrastructure) {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "99.99", "0.00")
	assertBalances(t, db, "B", "100.01", "0.00")
	if err := r.RollbackReferencedTransaction(ref); !errors.Is(err, ErrTransactionConflict) {
		t.Fatal(err)
	}
	if _, err := r.CommitReferencedTransaction(ref); !errors.Is(err, ErrTransactionConflict) {
		t.Fatal(err)
	}
	recovered, err := r.GetTransferRequest(context.Background(), admissionIdentity(), intent.RequestID)
	if err != nil || recovered.TransactionState != "APPROVED" {
		t.Fatal(recovered, err)
	}
	assertBalances(t, db, "B", "100.01", "0.00")
}

func TestPostgresBeneficiaryIntentUsesSimpleFoldAndStoredSnapshot(t *testing.T) {
	r, db := internalAccounts(t)
	intent, ref := internalFreeze(t, r, 1, false)
	intent.BeneficiaryName = "BOB"
	replay, err := r.AdmitTransfer(context.Background(), admissionIdentity(), intent)
	if err != nil || replay.BeneficiaryName != "Bob" || replay.TransactionID != ref.TransactionID || replay.NewTransactionCreated {
		t.Fatal(replay, err)
	}
	intent.BeneficiaryName = "Other"
	if _, err := r.AdmitTransfer(context.Background(), admissionIdentity(), intent); !errors.Is(err, ErrTransferIntentConflict) {
		t.Fatal(err)
	}
	execTestSQL(t, db, `UPDATE intermesh_accounts SET holder_name='Changed' WHERE account_id='B'`)
	if err := r.RollbackReferencedTransaction(ref); err != nil {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "100.00", "0.00")
	assertBalances(t, db, "B", "100.00", "0.00")
}

func TestPostgresReplayAndRecoveryBypassExhaustedVerificationQuota(t *testing.T) {
	r, db := internalAccounts(t)
	intent, ref := internalFreeze(t, r, 1, false)
	for i := 0; i < 19; i++ {
		if _, err := r.VerifyBeneficiary(context.Background(), admissionIdentity(), intent); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.VerifyBeneficiary(context.Background(), admissionIdentity(), intent); !errors.Is(err, ErrVerificationLimited) {
		t.Fatal(err)
	}
	before := admissionSnapshot(t, db)
	replay, err := r.AdmitTransfer(context.Background(), admissionIdentity(), intent)
	if err != nil || replay.NewTransactionCreated || replay.TransactionID != ref.TransactionID {
		t.Fatal(replay, err)
	}
	if _, err := r.GetTransferRequest(context.Background(), admissionIdentity(), intent.RequestID); err != nil {
		t.Fatal(err)
	}
	assertAdmissionUnchanged(t, db, before)
}

func TestPostgresTwoInstancesSameRequestReserveAndCreditOnlyOnce(t *testing.T) {
	r, db := internalAccounts(t)
	other := NewAccountRepository(db)
	intent := internalIntent(t, 1, false)
	start := make(chan struct{})
	results := make(chan dto.TransferAdmissionResult, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, repo := range []*AccountRepository{r, other} {
		wg.Add(1)
		go func(repo *AccountRepository) {
			defer wg.Done()
			<-start
			result, err := repo.AdmitTransfer(context.Background(), admissionIdentity(), intent)
			results <- result
			errs <- err
		}(repo)
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	created := 0
	id := ""
	for result := range results {
		if result.NewTransactionCreated {
			created++
		}
		if id != "" && id != result.TransactionID {
			t.Fatal("same request produced distinct transactions")
		}
		id = result.TransactionID
	}
	if created != 1 {
		t.Fatalf("reserved %d times", created)
	}
	assertBalances(t, db, "A", "99.99", "0.01")
	assertBalances(t, db, "B", "100.00", "0.00")
	ref := dto.TransactionReference{TransactionID: id, AccountID: "A", Amount: intent.Amount}
	if _, err := other.CommitReferencedTransaction(ref); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CommitReferencedTransaction(ref); !errors.Is(err, ErrTransactionConflict) {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "99.99", "0.00")
	assertBalances(t, db, "B", "100.01", "0.00")
}

func TestPostgresLostRefundAcknowledgmentRemainsUnknownWithoutDoubleRefund(t *testing.T) {
	r, db := internalAccounts(t)
	intent, ref := internalFreeze(t, r, 1, false)
	var schema string
	if err := db.QueryRow(`SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	connector, err := pq.NewConnector(fmt.Sprintf("host=%s port=55432 user=fin02_test dbname=postgres sslmode=disable search_path=%s", os.Getenv("INTERMESH_TEST_POSTGRES_SOCKET_DIR"), schema))
	if err != nil {
		t.Fatal(err)
	}
	lost := sql.OpenDB(lostAdmissionCommitConnector{connector})
	defer lost.Close()
	if err := NewAccountRepository(lost).RollbackReferencedTransaction(ref); !errors.Is(err, ErrTransactionCommitUnknown) {
		t.Fatal(err)
	}
	assertBalances(t, db, "A", "100.00", "0.00")
	assertBalances(t, db, "B", "100.00", "0.00")
	if err := r.RollbackReferencedTransaction(ref); !errors.Is(err, ErrTransactionConflict) {
		t.Fatal(err)
	}
	recovered, err := r.GetTransferRequest(context.Background(), admissionIdentity(), intent.RequestID)
	if err != nil || recovered.TransactionState != "FAILED" {
		t.Fatal(recovered, err)
	}
	assertBalances(t, db, "A", "100.00", "0.00")
}
