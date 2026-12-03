CREATE TABLE intermesh_transfer_requests (
    transfer_request_id UUID PRIMARY KEY,
    issuer TEXT NOT NULL
        CHECK (char_length(issuer) <= 2048 AND issuer ~ '[^[:space:]]'),
    subject TEXT NOT NULL
        CHECK (char_length(subject) <= 255 AND subject ~ '[^[:space:]]'),
    source_account_id VARCHAR(50) NOT NULL
        REFERENCES intermesh_accounts(account_id),
    target_iban VARCHAR(34) NOT NULL CHECK (target_iban ~ '[^[:space:]]'),
    amount NUMERIC(15,2) NOT NULL
        CHECK (amount > 0 AND amount <= 9999999999999.99),
    beneficiary_name TEXT NOT NULL CHECK (char_length(beneficiary_name) BETWEEN 1 AND 100),
    description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 140),
    allow_duplicate_pending_transfer BOOLEAN NOT NULL,
    admission_status VARCHAR(8) NOT NULL,
    rejection_code VARCHAR(40),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT ck_intermesh_request_admission CHECK (
        (
            admission_status = 'ADMITTED'
            AND rejection_code IS NULL
        )
        OR
        (
            admission_status = 'REJECTED'
            AND rejection_code IS NOT NULL
            AND rejection_code IN (
                'DUPLICATE_APPROVAL_REQUIRED',
                'DUPLICATE_APPROVAL_NOT_ELIGIBLE',
                'DUPLICATE_EXCEPTION_USED',
                'ACTIVE_CYCLE_BLOCKED',
                'ACTIVE_CYCLE_CONFLICT',
                'INSUFFICIENT_FUNDS',
                'DESTINATION_UNAVAILABLE',
                'BENEFICIARY_NO_MATCH',
                'SELF_TRANSFER_NOT_ALLOWED'
            )
        )
    )
);

ALTER TABLE intermesh_transactions
    ADD COLUMN transfer_request_id UUID NOT NULL,
    ADD COLUMN duplicate_pending_approved BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN ordinary_transaction_id VARCHAR(50),

    ADD CONSTRAINT fk_intermesh_transaction_request
        FOREIGN KEY (transfer_request_id)
        REFERENCES intermesh_transfer_requests(transfer_request_id),

    ADD CONSTRAINT uq_intermesh_transaction_request
        UNIQUE (transfer_request_id),

    ADD CONSTRAINT fk_intermesh_transaction_ordinary
        FOREIGN KEY (ordinary_transaction_id)
        REFERENCES intermesh_transactions(transaction_id),

    ADD CONSTRAINT ck_intermesh_duplicate_association CHECK (
        (
            ordinary_transaction_id IS NULL
            AND NOT duplicate_pending_approved
        )
        OR
        (
            ordinary_transaction_id IS NOT NULL
            AND duplicate_pending_approved
            AND transfer_request_id IS NOT NULL
            AND ordinary_transaction_id <> transaction_id
        )
    ),

    ADD CONSTRAINT ck_intermesh_registered_transaction CHECK (
        amount > 0 AND amount <= 9999999999999.99
        AND status IN ('PENDING', 'APPROVED', 'FAILED')
    );

CREATE UNIQUE INDEX uq_intermesh_ordinary_duplicate
    ON intermesh_transactions (ordinary_transaction_id)
    WHERE ordinary_transaction_id IS NOT NULL;

CREATE INDEX ix_intermesh_pending_transfer
    ON intermesh_transactions (source_account_id, target_iban, amount)
    WHERE status = 'PENDING';

-- Demo transfer history (fresh initialization only).
-- Each historical settlement debits its source and credits its recipient atomically.
DO $$
DECLARE
    transfer RECORD;
    sender intermesh_accounts%ROWTYPE;
    recipient intermesh_accounts%ROWTYPE;
    request_id UUID;
BEGIN
    FOR transfer IN
        SELECT * FROM (VALUES
            (1, 'ACC-1001', 'ACC-3003', 125.00, 'Dinner and shared expenses', TIMESTAMP '2026-11-23 10:00:00'),
            (2, 'ACC-3003', 'ACC-1001',  80.00, 'Birthday gift',  TIMESTAMP '2026-11-24 10:00:00'),
            (3, 'ACC-1001', 'ACC-3003', 250.00, 'Trip contribution',    TIMESTAMP '2026-11-25 10:00:00'),
            (4, 'ACC-3003', 'ACC-1001',  45.00, 'Movie tickets',      TIMESTAMP '2026-11-26 10:00:00'),
            (5, 'ACC-1001', 'ACC-3003',  35.00, 'Grocery reimbursement',        TIMESTAMP '2026-11-27 10:00:00'),
            (6, 'ACC-3003', 'ACC-1001', 110.00, 'Shared expenses',       TIMESTAMP '2026-11-28 10:00:00')
        ) AS demo(ordinal, source_id, destination_id, amount, description, requested_at)
        ORDER BY ordinal
    LOOP
        SELECT * INTO STRICT sender FROM intermesh_accounts WHERE account_id = transfer.source_id;
        SELECT * INTO STRICT recipient FROM intermesh_accounts WHERE account_id = transfer.destination_id;
        request_id := ('de000000-0000-4000-8000-' || lpad(transfer.ordinal::TEXT, 12, '0'))::UUID;

        UPDATE intermesh_accounts SET balance = balance - transfer.amount
            WHERE account_id = sender.account_id AND balance >= transfer.amount;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'Insufficient opening funds for demo transfer %', transfer.ordinal;
        END IF;
        UPDATE intermesh_accounts SET balance = balance + transfer.amount
            WHERE account_id = recipient.account_id;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'Recipient missing for demo transfer %', transfer.ordinal;
        END IF;

        INSERT INTO intermesh_transfer_requests (
            transfer_request_id, issuer, subject, source_account_id, target_iban,
            amount, beneficiary_name, description, allow_duplicate_pending_transfer,
            admission_status, created_at
        ) VALUES (
            request_id, 'https://seed.intermesh.example.invalid/realms/intermesh-bank',
            'demo-seed:' || sender.user_id, sender.account_id, recipient.iban,
            transfer.amount, recipient.holder_name, transfer.description, FALSE,
            'ADMITTED', transfer.requested_at AT TIME ZONE 'UTC'
        );
        INSERT INTO intermesh_transactions (
            transaction_id, transfer_request_id, source_account_id, destination_account_id,
            target_iban, amount, status, timestamp, settled_at
        ) VALUES (
            'TX-IM-' || request_id::TEXT, request_id, sender.account_id, recipient.account_id,
            recipient.iban, transfer.amount, 'APPROVED', transfer.requested_at,
            transfer.requested_at + INTERVAL '1 second'
        );
    END LOOP;
END $$;

