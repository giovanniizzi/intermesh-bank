package it.intermesh.bank.validation;

/** Canonical optional, single-line payment reference shared by all boundaries. */
public final class TransferDescriptions {
    private TransferDescriptions() {}

    public static String normalize(String value) {
        if (value == null) return "";
        for (int i = 0; i < value.length(); i++) {
            char c = value.charAt(i);
            if (Character.isISOControl(c)) throw invalid();
            if (Character.isHighSurrogate(c)) {
                if (++i >= value.length() || !Character.isLowSurrogate(value.charAt(i))) throw invalid();
            } else if (Character.isLowSurrogate(c)) throw invalid();
        }
        int start = 0, end = value.length();
        while (start < end && whitespace(value.codePointAt(start))) start += Character.charCount(value.codePointAt(start));
        while (end > start && whitespace(value.codePointBefore(end))) end -= Character.charCount(value.codePointBefore(end));
        String normalized = value.substring(start, end);
        if (normalized.indexOf('\u2028') >= 0 || normalized.indexOf('\u2029') >= 0) throw invalid();
        if (normalized.codePointCount(0, normalized.length()) > 140) throw invalid();
        return normalized;
    }

    private static boolean whitespace(int c) {
        return c == 0x20 || c == 0xA0 || c == 0x1680 || (c >= 0x2000 && c <= 0x200A)
                || c == 0x2028 || c == 0x2029 || c == 0x202F || c == 0x205F || c == 0x3000;
    }
    private static IllegalArgumentException invalid() {
        return new IllegalArgumentException("Description must be a single line of at most 140 characters");
    }
}
