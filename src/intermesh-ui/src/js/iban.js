// Intermesh Bank's proprietary demo format: CCkkNNNNNNNN, not ISO 13616.
export function normalizeIban(value) {
    return String(value).replace(/\p{White_Space}/gu, '').replace(/[a-z]/g, char => char.toUpperCase());
}

export function validateIban(value) {
    const iban = typeof value === 'string' ? normalizeIban(value) : '';
    if (!/^[A-Z]{2}[0-9]{10}$/.test(iban)) {
        throw new Error('Enter a 12-character IBAN: a two-letter country code followed by ten digits.');
    }
    const account = iban.slice(4);
    if (account === '00000000') throw new Error('The IBAN account number must be greater than zero.');
    let remainder = 0;
    for (const char of account + iban.slice(0, 2) + '00') {
        const digits = char >= 'A' ? String(char.charCodeAt(0) - 55) : char;
        for (const digit of digits) remainder = (remainder * 10 + Number(digit)) % 97;
    }
    if (iban.slice(2, 4) !== String(98 - remainder).padStart(2, '0')) {
        throw new Error('The IBAN check digits do not match. Check the recipient’s IBAN.');
    }
    return iban;
}

export function formatIban(value) {
    // Preserve stored opaque destinations; formatting must not change replay terms.
    try { return validateIban(value).match(/.{4}/g).join(' '); }
    catch { return String(value); }
}
