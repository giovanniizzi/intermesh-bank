package repository

import (
	"fmt"
	"intermesh-ledger/internal/dto"
	"intermesh-ledger/internal/iban"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func ibanSQL(t *testing.T, name string) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	content, err := os.ReadFile(filepath.Join(filepath.Dir(file), "../../../../applications/prerequisites/dependencies/postgresql", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func generatedIBAN(t *testing.T, country string, serial int64) string {
	t.Helper()
	value, err := iban.Generate(country, serial)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func seedIBANAccounts(t *testing.T, repo *AccountRepository) {
	t.Helper()
	_, inserts, found := strings.Cut(ibanSQL(t, "001.sql"), "INSERT INTO intermesh_accounts")
	if !found {
		t.Fatal("seed boundary missing")
	}
	inserts = "INSERT INTO intermesh_accounts" + inserts
	execTestSQL(t, repo.db, inserts)
}

func TestDemoIBANSeeds(t *testing.T) {
	rows := regexp.MustCompile(`VALUES \('([^']+)', '([^']+)', '([^']+)', '([^']+)', ([0-9.]+), ([0-9.]+)\)`).FindAllStringSubmatch(ibanSQL(t, "001.sql"), -1)
	want := [][]string{
		{"ACC-1001", "mario.rossi", "IT7900001001", "Mario Rossi", "10000.00", "0.00"},
		{"ACC-2002", "john.doe", "DE1100002002", "John Doe", "500.00", "0.00"},
		{"ACC-3003", "giovanni.izzi", "IT5400003003", "Giovanni Luca Izzi", "100.00", "0.00"},
	}
	if len(rows) != len(want) {
		t.Fatal("unexpected seed accounts")
	}
	for i, row := range rows {
		if !reflect.DeepEqual(row[1:], want[i]) || !iban.Valid(row[3]) {
			t.Fatalf("seed identity, balance or IBAN mismatch for %s", row[1])
		}
	}
}

func TestPostgresAccountCreationIBAN(t *testing.T) {
	repo, db := postgresRepository(t)
	seedIBANAccounts(t, repo)
	account, err := repo.CreateAccount(dto.AccountCreationPayloadDTO{UserID: "synthetic-owner", HolderName: "Synthetic Owner", InitialDeposit: exactAmount(t, "0")})
	if err != nil ||
		account.AccountID != "ACC-4000" || account.IBAN != generatedIBAN(t, "IT", 4000) || account.Balance != 0 {
		t.Fatalf("unexpected account creation: %v", err)
	}
	stored, err := repo.GetBalance(account.AccountID)
	if err != nil || stored != account {
		t.Fatal("stored and returned accounts differ")
	}
	var wg sync.WaitGroup
	created := make(chan dto.AccountDTO, 20)
	errors := make(chan error, 20)
	for range 20 {
		wg.Go(func() {
			value, err := repo.CreateAccount(dto.AccountCreationPayloadDTO{UserID: "synthetic-owner", HolderName: "Synthetic Owner", InitialDeposit: exactAmount(t, "12.30")})
			if err != nil {
				errors <- err
				return
			}
			created <- value
		})
	}
	wg.Wait()
	close(created)
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}
	seen := map[string]bool{account.IBAN: true}
	for value := range created {
		if !iban.Valid(value.IBAN) || seen[value.IBAN] || value.UserID != "synthetic-owner" || value.Balance != 12.30 {
			t.Fatal("concurrent creation changed identity, amount or IBAN uniqueness")
		}
		seen[value.IBAN] = true
	}
	if len(seen) != 21 {
		t.Fatal("missing created accounts")
	}
	// Reject exhausted identifiers instead of truncating or wrapping account digits.
	execTestSQL(t, db, `SELECT setval('intermesh_account_seq',99999999,false)`)
	last, err := repo.CreateAccount(dto.AccountCreationPayloadDTO{UserID: "synthetic-owner", InitialDeposit: exactAmount(t, "0")})
	if err != nil || last.AccountID != "ACC-99999999" || last.IBAN != generatedIBAN(t, "IT", 99_999_999) {
		t.Fatalf("last supported account sequence failed: %v", err)
	}
	if _, err := repo.CreateAccount(dto.AccountCreationPayloadDTO{UserID: "synthetic-owner", InitialDeposit: exactAmount(t, "0")}); err == nil {
		t.Fatal("out-of-range generation succeeded")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM intermesh_accounts").Scan(&count); err != nil || count != 25 {
		t.Fatal("failed generation inserted an account")
	}
}

func TestPostgresDemoInitialization(t *testing.T) {
	repo, db := postgresRepository(t)
	// Execute the complete public scripts, including their seeds, and verify a rebuild.
	for range 2 {
		func() {
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			for _, script := range []string{"001.sql", "002.sql", "003-transfer-requests.sql"} {
				if _, err := tx.Exec(ibanSQL(t, script)); err != nil {
					t.Fatalf("initialize %s: %v", script, err)
				}
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}()
		assertDemoInitialization(t, repo)
	}
}

func TestPostgresDemoHistoryInsufficientFundsRollsBackAllTransfers(t *testing.T) {
	repo, db := postgresRepository(t)
	seedIBANAccounts(t, repo)
	// The first two transfers can settle, but the third cannot debit €250.
	execTestSQL(t, db, `UPDATE intermesh_accounts SET balance=200.00 WHERE account_id='ACC-1001'`)
	before := admissionSnapshot(t, db)
	_, seeds, found := strings.Cut(ibanSQL(t, "003-transfer-requests.sql"), "-- Demo transfer history (fresh initialization only).")
	if !found {
		t.Fatal("transfer schema/demo-data boundary not found")
	}
	if _, err := db.Exec(seeds); err == nil || !strings.Contains(err.Error(), "Insufficient opening funds for demo transfer 3") {
		t.Fatalf("expected insufficient funds at transfer 3, got %v", err)
	}
	assertAdmissionUnchanged(t, db, before)
}

func assertDemoInitialization(t *testing.T, repo *AccountRepository) {
	t.Helper()
	db := repo.db
	var accounts, transactions, requests int
	if err := db.QueryRow(`SELECT
		(SELECT count(*) FROM intermesh_accounts),
		(SELECT count(*) FROM intermesh_transactions),
		(SELECT count(*) FROM intermesh_transfer_requests)`).Scan(&accounts, &transactions, &requests); err != nil {
		t.Fatal(err)
	}
	if accounts != 3 || transactions != 6 || requests != 6 {
		t.Fatalf("unexpected demo row counts: accounts=%d transactions=%d requests=%d", accounts, transactions, requests)
	}
	for _, seed := range []struct {
		id, owner, country string
		serial             int64
		balance            float64
	}{
		{"ACC-1001", "mario.rossi", "IT", 1001, 9825},
		{"ACC-2002", "john.doe", "DE", 2002, 500},
		{"ACC-3003", "giovanni.izzi", "IT", 3003, 275},
	} {
		account, err := repo.GetBalance(seed.id)
		if err != nil || account.AccountID != seed.id || account.UserID != seed.owner ||
			account.IBAN != generatedIBAN(t, seed.country, seed.serial) ||
			account.Balance != seed.balance || account.FrozenBalance != 0 {
			t.Fatalf("unexpected seed account: %s (%v)", seed.id, err)
		}
	}
	var total string
	if err := db.QueryRow(`SELECT sum(balance + frozen_balance)::text FROM intermesh_accounts`).Scan(&total); err != nil || total != "10600.00" {
		t.Fatalf("demo funds were not conserved: total=%s err=%v", total, err)
	}
	john, err := repo.GetHistory("ACC-2002")
	if err != nil || john == nil || len(john) != 0 {
		t.Fatalf("John's history changed: %+v (%v)", john, err)
	}
	assertDemoTransfers(t, repo)
	var next int64
	var called bool
	if err := db.QueryRow(`SELECT last_value, is_called FROM intermesh_account_seq`).Scan(&next, &called); err != nil {
		t.Fatal(err)
	}
	if next != 4000 || called {
		t.Fatal("expected the next generated account to use sequence value 4000")
	}
}

func assertDemoTransfers(t *testing.T, repo *AccountRepository) {
	t.Helper()
	transfers := []struct {
		source, destination, amount, description, beneficiary string
	}{
		{"ACC-1001", "ACC-3003", "125.00", "Dinner and shared expenses", "Giovanni Luca Izzi"},
		{"ACC-3003", "ACC-1001", "80.00", "Birthday gift", "Mario Rossi"},
		{"ACC-1001", "ACC-3003", "250.00", "Trip contribution", "Giovanni Luca Izzi"},
		{"ACC-3003", "ACC-1001", "45.00", "Movie tickets", "Mario Rossi"},
		{"ACC-1001", "ACC-3003", "35.00", "Grocery reimbursement", "Giovanni Luca Izzi"},
		{"ACC-3003", "ACC-1001", "110.00", "Shared expenses", "Mario Rossi"},
	}
	ibans := map[string]string{"ACC-1001": "IT7900001001", "ACC-3003": "IT5400003003"}
	for i, transfer := range transfers {
		id := fmt.Sprintf("de000000-0000-4000-8000-%012d", i+1)
		at := time.Date(2026, time.November, 23+i, 10, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
		var consistent bool
		err := repo.db.QueryRow(`SELECT
 t.source_account_id=$2 AND t.destination_account_id=$3 AND t.amount=$4
 AND t.transfer_request_id=$7 AND t.status='APPROVED'
 AND t.timestamp=$8::timestamp AND t.settled_at=$8::timestamp + INTERVAL '1 second'
 AND NOT t.duplicate_pending_approved AND t.ordinary_transaction_id IS NULL
 AND r.source_account_id=t.source_account_id AND r.target_iban=t.target_iban AND t.target_iban=b.iban
 AND r.amount=t.amount AND r.description=$5 AND r.beneficiary_name=$6 AND r.beneficiary_name=b.holder_name
 AND r.admission_status='ADMITTED' AND r.rejection_code IS NULL AND NOT r.allow_duplicate_pending_transfer
 AND r.created_at=($8::timestamp AT TIME ZONE 'UTC')
 AND r.issuer='https://seed.intermesh.example.invalid/realms/intermesh-bank' AND r.subject='demo-seed:' || a.user_id
 FROM intermesh_transactions t JOIN intermesh_transfer_requests r USING (transfer_request_id)
 JOIN intermesh_accounts a ON a.account_id=t.source_account_id
 JOIN intermesh_accounts b ON b.account_id=t.destination_account_id
 WHERE t.transaction_id=$1`, "TX-IM-"+id, transfer.source, transfer.destination, exactAmount(t, transfer.amount),
			transfer.description, transfer.beneficiary, id, at).Scan(&consistent)
		if err != nil || !consistent {
			t.Fatalf("demo transfer %d is inconsistent: %v", i+1, err)
		}
	}
	for _, account := range []string{"ACC-1001", "ACC-3003"} {
		history, err := repo.GetHistory(account)
		if err != nil || len(history) != 6 {
			t.Fatalf("history for %s: rows=%d err=%v", account, len(history), err)
		}
		seen := make(map[string]bool)
		incoming, outgoing := 0, 0
		for i, row := range history {
			index := len(transfers) - 1 - i
			transfer := transfers[index]
			id := fmt.Sprintf("TX-IM-de000000-0000-4000-8000-%012d", index+1)
			at := time.Date(2026, time.November, 23+index, 10, 0, 0, 0, time.UTC)
			settled := at.Add(time.Second).Format("2006-01-02 15:04:05")
			direction, counterparty := "OUTGOING", ibans[transfer.destination]
			if account == transfer.destination {
				direction, counterparty = "INCOMING", ibans[transfer.source]
				at = at.Add(time.Second)
				incoming++
			} else {
				outgoing++
			}
			if seen[row.TransactionID] || row.TransactionID != id || row.Direction != direction ||
				row.CounterpartyIBAN != counterparty || row.Description != transfer.description ||
				row.Amount != exactAmount(t, transfer.amount).Float64() || row.Status != "APPROVED" ||
				row.Timestamp != at.Format("2006-01-02 15:04:05") || row.SettledAt == nil || *row.SettledAt != settled {
				t.Fatalf("unexpected history for %s: %+v", account, row)
			}
			seen[row.TransactionID] = true
		}
		if incoming != 3 || outgoing != 3 {
			t.Fatalf("history directions for %s: incoming=%d outgoing=%d", account, incoming, outgoing)
		}
	}
}
