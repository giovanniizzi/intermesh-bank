# Application database scripts

The application database contains disposable demo data. Initialize an empty database
with these scripts in order:

| Script | Contents |
| --- | --- |
| [001.sql](001.sql) | Accounts, account sequence and three demo accounts with proprietary 12-character demo IBANs |
| [002.sql](002.sql) | Transaction history |
| [003-transfer-requests.sql](003-transfer-requests.sql) | Transfer request tracking, constraints, indexes and six settled demo transfers |

Use the intended application-owner role and the `public` schema. With the approved
connection settings supplied through standard PostgreSQL environment variables,
run from the repository root:

```sh
set -eu
: "${PGDATABASE:?Set the verified application database}"
: "${PGUSER:?Set the application owner role}"
export PGOPTIONS="${PGOPTIONS:-} -c search_path=public"
SQL_DIR=applications/prerequisites/dependencies/postgresql
psql -X -v ON_ERROR_STOP=1 --single-transaction -f "$SQL_DIR/001.sql"
psql -X -v ON_ERROR_STOP=1 --single-transaction -f "$SQL_DIR/002.sql"
psql -X -v ON_ERROR_STOP=1 --single-transaction -f "$SQL_DIR/003-transfer-requests.sql"
```

Each script runs in one transaction. Keep applications stopped if any
script fails; do not serve a partially initialized schema. Never place passwords
or connection strings in command arguments.

## Reinitializing the demo

Reinitialization deletes all application accounts, balances, transaction history
and transfer requests. Stop writers in both managed clusters through the approved
ACM workflow and verify that database connections have drained before resetting.
Do not rely on direct scaling while an enforcing Policy requires running replicas.

On the verified application database only, drop the application objects in
dependency order, then repeat the three initialization commands above:

```sql
BEGIN;
SET LOCAL lock_timeout = '10s';
DROP TABLE IF EXISTS public.intermesh_transactions;
DROP TABLE IF EXISTS public.intermesh_transfer_requests;
DROP TABLE IF EXISTS public.intermesh_accounts;
DROP SEQUENCE IF EXISTS public.intermesh_account_seq;
COMMIT;
```

Use a role authorized to drop these objects, and create the replacement objects
as the application owner. Do not drop the database, roles or `public` schema, or
change database infrastructure, storage, credentials or connection settings.
Unexpected dependencies must be reviewed rather than removed with `CASCADE`.

After initialization, expect three accounts, zero frozen balances, six APPROVED
transactions, six ADMITTED requests and an unused sequence starting at 4000. Verify
ownership and permissions, deploy the matching Ledger, Orchestrator and UI through ACM, then
use fresh browser sessions so discarded transfer request IDs are not reused.
Accounts created during previous demo sessions and their saved transfer request
IDs are discarded.

Intermesh Bank uses a proprietary 12-character demo IBAN: two uppercase country
letters, two MOD-97 check digits and eight account digits taken directly from the
positive account sequence (`1` through `99,999,999`). It does not claim ISO 13616
compliance or apply national banking rules. New accounts retain the `IT` prefix;
the three seeds are `IT7900001001`, `DE1100002002` and `IT5400003003`, with unchanged
account IDs, owners and starting balances. Deploy the matching Ledger and UI
with a clean demo initialization; existing rows are not automatically converted.

## Demo transaction history

`001.sql` supplies opening balances of €10,000.00 for Mario, €100.00 for Giovanni
and €500.00 for John. After the final schema constraints are installed, `003-transfer-requests.sql`
settles these six internal transfers in order:

| Date (2026) | Sender | Recipient | Amount | Description |
| --- | --- | --- | ---: | --- |
| November 23 | Mario Rossi | Giovanni Izzi | €125.00 | Dinner and shared expenses |
| November 24 | Giovanni Izzi | Mario Rossi | €80.00 | Birthday gift |
| November 25 | Mario Rossi | Giovanni Izzi | €250.00 | Trip contribution |
| November 26 | Giovanni Izzi | Mario Rossi | €45.00 | Movie tickets |
| November 27 | Mario Rossi | Giovanni Izzi | €35.00 | Grocery reimbursement |
| November 28 | Giovanni Izzi | Mario Rossi | €110.00 | Shared expenses |

Each transfer debits the sender's available funds and credits the recipient once.
All six settlements run in one atomic SQL block with a sufficient-funds check for
each debit. Each has one ADMITTED request and one APPROVED financial transaction;
incoming and outgoing history are derived from that shared row. Beneficiary names
use the existing account-holder labels, including `Giovanni Luca Izzi`.

Final balances are **Mario €9,825.00, Giovanni €275.00 and John €500.00**, with
€10,600.00 total funds and no frozen funds. Mario and Giovanni each see three
incoming and three outgoing entries. John's history remains empty.

Request UUIDs are `de000000-0000-4000-8000-000000000001` through
`de000000-0000-4000-8000-000000000006`; transaction IDs add the `TX-IM-` prefix.
Requests are dated at 10:00:00 UTC on the listed dates and settle one second later.
The history timestamps retain those fixed wall-clock values. Synthetic seed subjects
(`demo-seed:<owner>`) and the nonfunctional issuer
`https://seed.intermesh.example.invalid/realms/intermesh-bank` identify initialization
data, not authenticated Keycloak sessions. These historical requests are not intended
for browser replay or recovery; account owners access them through authorized history.

Seeding runs only during fresh SQL initialization. It does not call Fraud Analytics,
run at application startup or update an existing database incrementally. Do not
rerun `003-transfer-requests.sql` alone; use the complete disposable-database reset
procedure above.

## Internal transfers

Transfers require a valid Intermesh Bank IBAN and a beneficiary name matching the
recipient account's stored `holder_name`. Names contain 1–100 Unicode code points,
with whitespace trimmed and collapsed. Ledger compares them with Unicode simple
case folding, without NFC normalization, accent removal or fuzzy matching. For
example, `ß` and `ss` differ. Account-holder labels are demo data, not verified legal
identities. Verification never returns the stored name.

The UI requires MATCH from the authenticated verification endpoint before review
and confirmation. Ledger validates the beneficiary again during admission and
settlement. Verification and first-time admissions share a budget of 20 checks per
minute per `(iss, sub)` per Ledger instance, with at most 4,096 active subjects.
This bounds local abuse; it is **not a global multicluster rate limit**. Replicas,
restarts and routing can increase the effective allowance. Replay and recovery do
not consume this budget.

Freeze moves the amount from available to reserved funds and records a fixed
recipient account. Commit atomically consumes that reservation, credits the
recipient and marks the same transaction APPROVED with `settled_at`. Compensation
restores only a PENDING source reservation and marks it FAILED. A changed
beneficiary, changed recipient IBAN or insufficient recipient capacity at settlement
atomically releases the reservation and marks it FAILED. Infrastructure failures
roll back the entire SQL operation; a lost commit response leaves the outcome
unconfirmed until recovery. Terminal transactions cannot be finalized again.

All money-changing paths lock participating accounts in account-ID order before
locking the financial transaction. No locks span Fraud Analytics or other HTTP
calls. The available-plus-reserved balance limit preserves capacity to refund a
reservation even after receiving other transfers. Transfers to the same account
are rejected; different accounts of the same owner are supported. External
recipient accounts are unsupported.

Each transfer has one authoritative transaction row. History exposes
`transaction_id`, `direction`, `counterparty_iban`, `description`, positive `amount`,
`status`, `timestamp` and nullable `settled_at`. Senders see OUTGOING activity for all
states. Recipients see only APPROVED INCOMING activity, dated at settlement, with
the source IBAN as counterparty. Outgoing `timestamp` records admission; incoming
`timestamp` records settlement. `settled_at` is present for every APPROVED row.
Outgoing history retains the requested recipient
IBAN. Descriptions are stored once on transfer requests. Source account metadata
is read when history is queried; it is not a historical snapshot of an account's
previous IBAN.

Descriptions remain optional single-line text limited to 140 Unicode code points
after Unicode trimming. Same-request intent checks include description and the
submitted normalized beneficiary name; beneficiary comparison uses the same
simple-fold rule. Duplicate-pending detection remains source/destination/amount
based. Replay never reruns Fraud Analytics or completes an existing PENDING
transfer. There are no automatic financial POST retries.

Deploy Ledger, Orchestrator and UI together after a clean initialization, with
writers stopped in both clusters and no in-flight transfers. Old saved browser
requests belong to the discarded database; use fresh application sessions. No
incremental migration or mixed-version deployment is supported.
