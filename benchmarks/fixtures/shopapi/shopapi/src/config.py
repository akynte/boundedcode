"""shopapi configuration.

Config files are KEY: value lines; '#' starts a comment.
"""


def parse_config(text: str) -> dict:
    """Parse KEY: value lines into a dict."""
    out = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or ":" not in line:
            continue
        key, _, value = line.partition(":")
        out[key.strip()] = value.strip()
    return out
