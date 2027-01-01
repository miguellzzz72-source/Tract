package dev.pages.tractledger;

import java.math.BigDecimal;
import java.math.BigInteger;

/** Amounts in minor units, as cents are. */
public final class Money {
    private Money() {}

    /**
     * Reads a decimal text into minor units: {@code Money.minor("150.00", 100)} is 15000. It takes a
     * text because 0.1 + 0.2 is not 0.3 in a double.
     */
    public static BigInteger minor(String decimal, int precision) {
        if (!decimal.matches("\\d+(\\.\\d+)?")) throw new IllegalArgumentException("\"" + decimal + "\" is not an amount. Write it as \"1234.56\"");
        try {
            return new BigDecimal(decimal).multiply(BigDecimal.valueOf(precision)).toBigIntegerExact();
        } catch (ArithmeticException e) {
            throw new IllegalArgumentException("\"" + decimal + "\" has more decimal places than a precision of " + precision + " holds", e);
        }
    }

    /** Writes minor units as a decimal text: {@code Money.plain(BigInteger.valueOf(15000), 100)} is "150.00". */
    public static String plain(BigInteger minor, int precision) {
        return new BigDecimal(minor, String.valueOf(precision).length() - 1).toPlainString();
    }
}
