package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPostgresBeneficiaryHTTPBoundary(t *testing.T) {
	db, mux := postgresTransferMux(t)
	body := `{"account_id":"SOURCE","target_account":"IT7900001001","beneficiary_name":"  mario  ROSSI "}`
	for _, tc := range []struct {
		name, body string
		status     int
		result     string
	}{
		{"match", body, 200, "MATCH"},
		{"mismatch", strings.Replace(body, "mario  ROSSI", "Wrong", 1), 200, "NO_MATCH"},
		{"unavailable", strings.Replace(body, "IT7900001001", "DE1100002002", 1), 200, "UNAVAILABLE"},
		{"duplicate", strings.Replace(body, `"SOURCE"`, `"SOURCE","account_id":"OTHER"`, 1), 400, ""},
		{"unknown field", strings.TrimSuffix(body, "}") + `,"verified":true}`, 400, ""},
		{"malformed Unicode", strings.Replace(body, "mario  ROSSI", string([]byte{0xff}), 1), 400, ""},
		{"invalid IBAN", strings.Replace(body, "IT7900001001", "IT7800001001", 1), 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, transferTestRequest("POST", "/v1/ledger/beneficiaries/verify", tc.body))
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if tc.result != "" {
				var result map[string]string
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result["status"] != tc.result {
					t.Fatal(result, err)
				}
				if len(result) > 2 || result["holder_name"] != "" {
					t.Fatal("name disclosed")
				}
			}
		})
	}
	before := transferHTTPSnapshot(t, db)
	r := transferTestRequest("POST", "/v1/ledger/beneficiaries/verify", body)
	r.Header.Del("X-Intermesh-Subject")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	r = transferTestRequest("POST", "/v1/ledger/beneficiaries/verify", body)
	r.Header.Set("X-Intermesh-Owner-Key", "another")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
	assertTransferHTTPSnapshot(t, db, before)
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM intermesh_transactions`).Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}
