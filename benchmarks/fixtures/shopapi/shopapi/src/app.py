"""shopapi application: loads configuration through src.config."""

import sys

sys.path.insert(0, str(__import__("pathlib").Path(__file__).resolve().parent))

from config import parse_config  # noqa: E402


def load(text: str) -> dict:
    """Return the parsed configuration of text."""
    return parse_config(text)
