package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"intermesh-ledger/internal/repository"
	"intermesh-ledger/internal/testutil"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostgresHTTPTransactionLifecycle(t *testing.T) {
	db := testutil.Postgres(t)
	execHTTPTestSQL(t, db, `INSERT INTO intermesh_accounts(account_id,user_id,iban,holder_name,balance) VALUES ('DESTINATION','recipient','IT7900001001','Mario Rossi',0)`)
	execHTTPTestSQL(t, db, `INSERT INTO intermesh_accounts (account_id,user_id,iban,holder_name,balance)
		VALUES ('SOURCE','synthetic-user','TEST-IBAN','Synthetic Test',100.00),
		('OTHER','synthetic-other','OTHER-IBAN','Synthetic Other',100.00)`)
	mux := NewRouter(repository.NewAccountRepository(db))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	post := func(endpoint, body string, status int) []byte {
		t.Helper()
		request, err := http.NewRequest("POST", server.URL+"/v1/ledger/"+endpoint, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Intermesh-Issuer", "https://issuer.example.invalid/realms/demo")
		request.Header.Set("X-Intermesh-Subject", "synthetic-subject")
		request.Header.Set("X-Intermesh-Owner-Key", "synthetic-user")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		content, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != status {
			t.Fatalf("%s: status=%d body=%s err=%v", endpoint, response.StatusCode, content, err)
		}
		return content
	}
	sequence := 0
	freeze := func(amount string) string {
		t.Helper()
		sequence++
		return decodeAcknowledgment(t, post("freeze", fmt.Sprintf(`{"transfer_request_id":"00000000-0000-4000-8000-%012d","account_id":"SOURCE","target_account":"IT7900001001","beneficiary_name":"Mario Rossi","amount":%s,"allowDuplicatePendingTransfer":false}`, sequence, amount), 200))
	}
	ref := func(id, account, amount string) string {
		return fmt.Sprintf(`{"transaction_id":%q,"account_id":%q,"amount":%s}`, id, account, amount)
	}
	a, b := freeze("12.30"), freeze("0.01")
	if a == b {
		t.Fatal("freeze IDs must be distinct")
	}
	assertHTTPDBState(t, db, "87.69", "12.31", map[string]string{a: "PENDING", b: "PENDING"})
	for _, endpoint := range []string{"commit", "unfreeze"} {
		for _, tc := range []struct {
			body   string
			status int
		}{
			{`{"account_id":"SOURCE","amount":12.30}`, 400},
			{ref("UNKNOWN", "SOURCE", "12.30"), 404},
			{ref(a, "OTHER", "12.30"), 404},
			{ref(a, "MISSING", "12.30"), 404},
			{ref(a, "SOURCE", "12.31"), 409},
		} {
			post(endpoint, tc.body, tc.status)
			assertHTTPDBState(t, db, "87.69", "12.31", map[string]string{a: "PENDING", b: "PENDING"})
		}
	}
	body := post("commit", ref(a, "SOURCE", "12.3000"), 200)
	var ack map[string]string
	if err := json.Unmarshal(body, &ack); err != nil || len(ack) != 2 || ack["status"] != "COMMITTED" || ack["transaction_id"] != a {
		t.Fatalf("commit acknowledgment: %s %v", body, err)
	}
	assertHTTPDBState(t, db, "87.69", "0.01", map[string]string{a: "APPROVED", b: "PENDING"})
	post("unfreeze", ref(b, "SOURCE", "0.01"), 200)
	for _, endpoint := range []string{"commit", "unfreeze"} {
		post(endpoint, ref(a, "SOURCE", "12.30"), 409)
		post(endpoint, ref(b, "SOURCE", "0.01"), 409)
		assertHTTPDBState(t, db, "87.70", "0.00", map[string]string{a: "APPROVED", b: "FAILED"})
	}
	// Incompatible frozen assets must return a conflict without changing status.
	c := freeze("1.00")
	execHTTPTestSQL(t, db, `UPDATE intermesh_accounts SET frozen_balance=0 WHERE account_id='SOURCE'`)
	for _, endpoint := range []string{"commit", "unfreeze"} {
		post(endpoint, ref(c, "SOURCE", "1.00"), 409)
		assertHTTPDBState(t, db, "86.70", "0.00", map[string]string{c: "PENDING"})
	}
	// A real SQL failure after the balance update must roll back and stay sanitized.
	execHTTPTestSQL(t, db, `UPDATE intermesh_accounts SET frozen_balance=1 WHERE account_id='SOURCE';
		CREATE FUNCTION fail_status() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic private detail'; END $$;
		CREATE TRIGGER fail_status BEFORE UPDATE ON intermesh_transactions FOR EACH ROW EXECUTE FUNCTION fail_status()`)
	for _, endpoint := range []string{"commit", "unfreeze"} {
		content := post(endpoint, ref(c, "SOURCE", "1.00"), 500)
		if strings.Contains(string(content), "synthetic") {
			t.Fatal("database details leaked")
		}
		assertHTTPDBState(t, db, "86.70", "1.00", map[string]string{c: "PENDING"})
	}
}

func execHTTPTestSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func assertHTTPDBState(t *testing.T, db *sql.DB, balance, frozen string, statuses map[string]string) {
	t.Helper()
	var b, f string
	if err := db.QueryRow(`SELECT balance::text,frozen_balance::text FROM intermesh_accounts WHERE account_id='SOURCE'`).Scan(&b, &f); err != nil {
		t.Fatal(err)
	}
	if b != balance || f != frozen {
		t.Fatalf("balance=%s frozen=%s, want %s/%s", b, f, balance, frozen)
	}
	for id, want := range statuses {
		var status, destination string
		if err := db.QueryRow(`SELECT status,target_iban FROM intermesh_transactions WHERE transaction_id=$1`, id).Scan(&status, &destination); err != nil {
			t.Fatal(err)
		}
		if status != want || destination != "IT7900001001" {
			t.Fatalf("transaction %s: status=%s destination=%s", id, status, destination)
		}
	}
}
