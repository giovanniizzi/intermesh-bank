package it.intermesh.bank.validation;

/** Lexical validation only. Ledger performs authoritative Unicode simple-fold matching. */
public final class BeneficiaryNames {
    private BeneficiaryNames() {}
    public static String normalize(String value) {
        if (value == null) throw new IllegalArgumentException("Beneficiary name is required");
        if (value.indexOf('\u2028') >= 0 || value.indexOf('\u2029') >= 0) throw new IllegalArgumentException("Invalid beneficiary name");
        if (value.codePoints().anyMatch(Character::isISOControl)) throw new IllegalArgumentException("Invalid beneficiary name");
        String normalized = value.replaceAll("[\\x{0020}\\x{00a0}\\x{1680}\\x{2000}-\\x{200a}\\x{202f}\\x{205f}\\x{3000}]+", " ");
        normalized=TransferDescriptions.normalize(normalized);
        if (normalized.isEmpty() || normalized.codePointCount(0, normalized.length()) > 100) throw new IllegalArgumentException("Invalid beneficiary name");
        return normalized;
    }
}
