from __future__ import annotations

from decimal import Decimal, InvalidOperation
from typing import TypedDict

_USUAL = {"JPY": 0, "CLP": 0, "PYG": 0, "KRW": 0, "VND": 0, "ISK": 0, "BHD": 3, "KWD": 3, "OMR": 3, "TND": 3, "JOD": 3}


class Money(TypedDict):
    precise_amount: int
    precision: int
    currency: str


def money(decimal: str | Decimal | int, currency: str, places: int | None = None) -> Money:
    """Gives the fields of a transaction: ``{**money("150.00", "BRL"), "reference": ...}``.

    It refuses a float, because 0.1 + 0.2 is not 0.3 in one.
    """
    if isinstance(decimal, (float, bool)):
        raise TypeError('write the amount as a text, as in "150.00", or as a Decimal')
    try:
        value = Decimal(decimal)
    except InvalidOperation:
        raise ValueError(f'{decimal!r} is not an amount. Write it as "1234.56"') from None
    if not value.is_finite() or value < 0:
        raise ValueError(f"{decimal!r} is not an amount")
    digits = _USUAL.get(currency, 2) if places is None else places
    minor = value.scaleb(digits)
    if minor != int(minor):
        raise ValueError(f"{currency} has {digits} decimal places, and {decimal!r} has more")
    return {"precise_amount": int(minor), "precision": 10**digits, "currency": currency}


def plain(minor: int, precision: int) -> str:
    """Writes minor units as a decimal text: ``plain(15000, 100)`` is ``"150.00"``."""
    places = len(str(int(precision))) - 1
    return f"{Decimal(minor).scaleb(-places):.{places}f}"
