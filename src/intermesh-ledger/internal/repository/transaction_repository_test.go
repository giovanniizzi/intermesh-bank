package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"intermesh-ledger/internal/dto"
	"io"
	"strings"
	"testing"
)

func TestReferenceValidationBeforeSQL(t *testing.T) {
	repo := NewAccountRepository(nil)
	valid := dto.TransactionReference{TransactionID: "TX-IM-legacy", AccountID: "SOURCE", Amount: exactAmount(t, "12.30")}
	for _, ref := range []dto.TransactionReference{
		{}, {TransactionID: valid.TransactionID, AccountID: valid.AccountID},
		{TransactionID: " ", AccountID: valid.AccountID, Amount: valid.Amount},
		{TransactionID: strings.Repeat("x", 51), AccountID: valid.AccountID, Amount: valid.Amount},
		{TransactionID: valid.TransactionID, AccountID: "", Amount: valid.Amount},
		{TransactionID: valid.TransactionID, AccountID: valid.AccountID, Amount: exactAmount(t, "0")},
	} {
		for _, restore := range []bool{false, true} {
			if err := repo.finalizeTransaction(ref, restore); !errors.Is(err, ErrInvalidTransactionReference) {
				t.Fatalf("invalid reference must fail before database access: %v", err)
			}
		}
	}

}

// Failure injection exercises every database step, with real PostgreSQL tests
// separately establishing row-lock, arithmetic and atomicity behavior.
func TestFinalizationSQLContract(t *testing.T) {
	for _, restore := range []bool{false, true} {
		steps := 10
		if restore {
			steps = 8
		}
		for fail := -1; fail < steps; fail++ {
			state := &scriptState{restore: restore, failStep: fail}
			db := sql.OpenDB(scriptConnector{state})
			ref := dto.TransactionReference{TransactionID: "TX", AccountID: "SOURCE", Amount: exactAmount(t, "12.30")}
			err := NewAccountRepository(db).finalizeTransaction(ref, restore)
			if (fail >= 0) != (err != nil) {
				t.Fatalf("restore=%v fail=%d step=%d err=%v", restore, fail, state.step, err)
			}
			if fail < 0 && state.step != steps {
				t.Fatalf("unexpected lifecycle %d", state.step)
			}
			if fail > 0 && fail < steps-1 && !state.rolledBack {
				t.Fatal("missing rollback")
			}
			db.Close()
		}
	}
}

type scriptState struct {
	step, failStep      int
	restore, rolledBack bool
}

func (s *scriptState) next() error {
	step := s.step
	s.step++
	if step == s.failStep {
		return errors.New("synthetic SQL failure")
	}
	return nil
}

type scriptConnector struct{ state *scriptState }
type scriptDriver struct{}
type scriptConn struct{ state *scriptState }
type scriptTx struct{ state *scriptState }
type scriptRows struct {
	values  []driver.Value
	columns int
}

func (c scriptConnector) Connect(context.Context) (driver.Conn, error) {
	return scriptConn{c.state}, nil
}
func (scriptConnector) Driver() driver.Driver          { return scriptDriver{} }
func (scriptDriver) Open(string) (driver.Conn, error)  { return nil, errors.New("use connector") }
func (scriptConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (scriptConn) Close() error                        { return nil }
func (c scriptConn) Begin() (driver.Tx, error)         { return scriptTx{c.state}, c.state.next() }
func (t scriptTx) Commit() error                       { return t.state.next() }
func (t scriptTx) Rollback() error                     { t.state.rolledBack = true; return nil }
func (c scriptConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	values := []driver.Value{"DESTINATION"}
	switch {
	case strings.Contains(q, "FOR UPDATE OF t"):
		values = []driver.Value{"PENDING", "DESTINATION", true, true}
		if args[2].Value != "12.30" {
			return nil, errors.New("inexact amount")
		}
	case strings.Contains(q, "FOR UPDATE"):
		if (c.state.step == 2 && args[0].Value != "DESTINATION") || (c.state.step == 3 && args[0].Value != "SOURCE") {
			return nil, errors.New("wrong account lock order")
		}
	case strings.Contains(q, "validate"):
	default:
		if strings.Contains(q, "holder_name") {
			values = []driver.Value{"Mario Rossi", "Mario Rossi", true}
		}
	}
	return &scriptRows{values: values, columns: len(values)}, c.state.next()
}
func (c scriptConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	return driver.RowsAffected(1), c.state.next()
}
func (r *scriptRows) Columns() []string { names := make([]string, r.columns); return names }
func (*scriptRows) Close() error        { return nil }
func (r *scriptRows) Next(values []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(values, r.values)
	r.values = nil
	return nil
}
