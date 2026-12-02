DROP TABLE IF EXISTS intermesh_transactions;

CREATE TABLE intermesh_transactions (
    transaction_id VARCHAR(50) PRIMARY KEY,
    source_account_id VARCHAR(50) NOT NULL REFERENCES intermesh_accounts(account_id),
    destination_account_id VARCHAR(50) NOT NULL REFERENCES intermesh_accounts(account_id),
    target_iban VARCHAR(34) NOT NULL,
    amount NUMERIC(15, 2) NOT NULL CHECK (amount > 0),
    status VARCHAR(20) NOT NULL CHECK (status IN ('PENDING','APPROVED','FAILED')),
    timestamp TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    settled_at TIMESTAMP,
    CHECK (source_account_id <> destination_account_id),
    CHECK ((status = 'APPROVED') = (settled_at IS NOT NULL))
);

CREATE INDEX ix_intermesh_incoming_history
    ON intermesh_transactions (destination_account_id, settled_at DESC, transaction_id)
    WHERE status = 'APPROVED';
