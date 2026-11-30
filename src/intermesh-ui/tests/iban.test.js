import { normalizeIban, validateIban, formatIban } from '../src/js/iban.js';

const assert = (value, message) => { if (!value) throw new Error(message); };
const rejected = value => { try { validateIban(value); return false; } catch { return true; } };
// Go generation/validation and browser validation share these expected outcomes.
const examples = JSON.parse(readFile('src/intermesh-ledger/internal/iban/testdata/examples.json'));
assert(examples.generated.length && examples.normalized.length && examples.invalid.length, 'Shared cases missing');
for (const { iban } of examples.generated) {
    assert(validateIban(iban) === iban, 'Go-generated IBAN rejected: ' + iban);
    assert(formatIban(iban) === iban.match(/.{4}/g).join(' '), 'Display grouping differs');
    assert(normalizeIban(formatIban(iban)) === iban, 'Display changed the underlying value');
    for (let i = 2; i < iban.length; i++) {
        const bad = iban.slice(0, i) + String((Number(iban[i]) + 1) % 10) + iban.slice(i + 1);
        assert(rejected(bad), 'Invalid checksum accepted: ' + bad);
    }
}
for (const { input, iban } of examples.normalized) {
    assert(normalizeIban(input) === iban && normalizeIban(iban) === iban, 'Normalization differs from Go');
    assert(validateIban(input) === iban, 'Normalized input rejected');
}
for (const value of examples.invalid) assert(rejected(value), 'Invalid format accepted: ' + JSON.stringify(value));
for (const value of [null, undefined, true, false, 123456789012, {}, [], NaN, Infinity]) {
    assert(rejected(value), 'Invalid input type accepted');
}
for (const value of ['<svg/onload=alert(1)>', 'IT60X0542811101000000123456', 'DE89370400440532013000']) {
    assert(formatIban(value) === value, 'Stored opaque destination changed');
}
const seeds = readFile('applications/prerequisites/dependencies/postgresql/001.sql');
const seeded = [...seeds.matchAll(/VALUES \('([^']+)', '[^']+', '([^']+)'/g)];
assert(seeded.length === 3, 'Unexpected seed accounts');
for (const [, account, iban] of seeded) {
    assert(validateIban(iban) === iban, 'SQL seed rejected: ' + account);
    assert(examples.generated.some(row => row.iban === iban && account === 'ACC-' + row.serial), 'Seed differs from Go generation');
}
print(`PASS demo IBAN: ${examples.generated.length} generated, ${examples.normalized.length} normalized, ${examples.invalid.length} invalid shared cases; checksum mutations, seeds and presentation`);
