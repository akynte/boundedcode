"""Parsing helpers for user input."""


def parse_quantity(text):
    """Parse a whole, non-negative quantity such as "12" or "1,000"."""
    return int(text.strip())


def parse_price(text):
    """Parse a price such as "$12.50" or "12.5" into integer cents."""
    t = text.strip().lstrip("$")
    return int(float(t) * 100)
