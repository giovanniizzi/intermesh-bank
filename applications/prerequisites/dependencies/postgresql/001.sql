DROP TABLE IF EXISTS intermesh_transactions;
DROP TABLE IF EXISTS intermesh_transfer_requests;

DROP TABLE IF EXISTS intermesh_accounts;
DROP SEQUENCE IF EXISTS intermesh_account_seq;

CREATE SEQUENCE intermesh_account_seq START WITH 4000;

CREATE TABLE intermesh_accounts (
    account_id VARCHAR(50) PRIMARY KEY,   
    user_id VARCHAR(50) NOT NULL,         
    iban VARCHAR(34) NOT NULL UNIQUE,
    holder_name VARCHAR(100) NOT NULL,
    balance NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    frozen_balance NUMERIC(15, 2) NOT NULL DEFAULT 0.00,
    CONSTRAINT ck_intermesh_balances CHECK (
        balance >= 0 AND frozen_balance >= 0
        AND balance + frozen_balance <= 9999999999999.99
    )
);

INSERT INTO intermesh_accounts (account_id, user_id, iban, holder_name, balance, frozen_balance) 
VALUES ('ACC-1001', 'mario.rossi', 'IT7900001001', 'Mario Rossi', 10000.00, 0.00);

INSERT INTO intermesh_accounts (account_id, user_id, iban, holder_name, balance, frozen_balance) 
VALUES ('ACC-2002', 'john.doe', 'DE1100002002', 'John Doe', 500.00, 0.00);

INSERT INTO intermesh_accounts (account_id, user_id, iban, holder_name, balance, frozen_balance) 
VALUES ('ACC-3003', 'giovanni.izzi', 'IT5400003003', 'Giovanni Luca Izzi', 100.00, 0.00);
