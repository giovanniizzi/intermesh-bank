# Intermesh Bank demo IBAN

Intermesh Bank uses a proprietary **12-character** identifier called IBAN in the
UI, API and database. It is not an ISO 13616 IBAN and must not be used for real
payments.

The format is `CCkkNNNNNNNN`: two uppercase ASCII country-code letters, two
MOD-97 check digits and eight numeric account digits. A positive PostgreSQL
account-sequence value (`1` through `99,999,999`) supplies the account digits,
including leading zeros. No offsets, bank/branch codes, domestic checksums or
national-format rules are applied. Country codes follow the two-letter ISO
convention; callers supply the intended code, and no country registry is loaded.

`internal/iban` contains three functions:

- `Generate(country, serial)` creates the deterministic identifier from explicit
  components, rejecting malformed country codes and out-of-range serials.
- `Normalize(value)` removes Unicode White_Space characters and uppercases ASCII
  letters without repairing punctuation or other malformed characters.
- `Valid(value)` requires canonical 12-character input, a nonzero account component
  and the calculated MOD-97 check digits. Normalize user input explicitly first.

Ledger account provisioning uses `Generate("IT", sequenceValue)`. The SQL seeds
use `IT7900001001`, `DE1100002002` and `IT5400003003`. Generation and validation
use only the Go standard library. The JavaScript frontend uses the same rules,
normalizes new recipient input and displays valid identifiers in groups of four.
Both test suites consume [shared examples](testdata/examples.json).

The transfer API requires a canonical Intermesh Bank IBAN, an existing internal
recipient account and a matching beneficiary name. Format validation alone does
not prove account existence or payment eligibility. Ledger revalidates the stored
beneficiary before atomically settling an admitted transfer. See the
[database contract](../../../../applications/prerequisites/dependencies/postgresql/README.md#internal-transfers).

Use the documented clean initialization of the disposable application database
when adopting these seed identifiers. Deploy the matching Ledger and UI together;
existing rows are not automatically converted.
