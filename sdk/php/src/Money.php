<?php

declare(strict_types=1);

namespace Tract;

/** Amounts in minor units, as cents are. */
final class Money
{
    private const USUAL = ['JPY' => 0, 'CLP' => 0, 'PYG' => 0, 'KRW' => 0, 'VND' => 0, 'ISK' => 0, 'BHD' => 3, 'KWD' => 3, 'OMR' => 3, 'TND' => 3, 'JOD' => 3];

    /**
     * Gives the fields of a transaction: [...Money::of('150.00', 'BRL'), 'reference' => ...].
     * It takes a text because 0.1 + 0.2 is not 0.3 in a float.
     *
     * @return array{precise_amount: int, precision: int, currency: string}
     */
    public static function of(string $decimal, string $currency, ?int $places = null): array
    {
        $places ??= self::USUAL[$currency] ?? 2;
        if (preg_match('/^(\d+)(?:\.(\d+))?\z/', $decimal, $parts) !== 1) {
            throw new \InvalidArgumentException("\"{$decimal}\" is not an amount. Write it as \"1234.56\"");
        }
        $fraction = rtrim($parts[2] ?? '', '0');
        if (strlen($fraction) > $places) {
            throw new \InvalidArgumentException("{$currency} has {$places} decimal places, and \"{$decimal}\" has more");
        }
        $digits = ltrim($parts[1] . str_pad($fraction, $places, '0'), '0');
        $minor = (int) ($digits === '' ? '0' : $digits);
        if ((string) $minor !== ($digits === '' ? '0' : $digits)) {
            throw new \OverflowException("\"{$decimal}\" does not fit in an int");
        }

        return ['precise_amount' => $minor, 'precision' => 10 ** $places, 'currency' => $currency];
    }

    /** Writes minor units as a decimal text: Money::plain(15000, 100) is "150.00". */
    public static function plain(int|string $minor, int $precision): string
    {
        $places = strlen((string) $precision) - 1;
        $text = (string) $minor;
        $negative = str_starts_with($text, '-');
        $digits = str_pad(ltrim($text, '-'), $places + 1, '0', STR_PAD_LEFT);

        return ($negative ? '-' : '') . ($places === 0 ? $digits : substr($digits, 0, -$places) . '.' . substr($digits, -$places));
    }
}
