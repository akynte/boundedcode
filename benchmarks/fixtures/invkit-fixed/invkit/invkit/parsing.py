"""Parsing helpers for user input."""
import re
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP


def parse_quantity(text):
    """Parse a whole, non-negative quantity such as "12" or "1,000"."""
    t = text.strip()
    if not re.fullmatch(r"\d{1,3}(,\d{3})*|\d+", t):
        raise ValueError(f"invalid quantity: {text!r}")
    return int(t.replace(",", ""))


def parse_price(text):
    """Parse a price such as "$12.50" or "12.5" into integer cents."""
    t = text.strip().lstrip("$")
    try:
        d = Decimal(t)
    except InvalidOperation:
        raise ValueError(f"invalid price: {text!r}")
    return int((d * 100).quantize(Decimal("1"), rounding=ROUND_HALF_UP))
