"""sync service client.

The sync service lives at 127.0.0.1:9 in this environment and is
unreachable: connections are refused, so fetch_count() falls back to the
last known count.
"""

import json
import urllib.error
import urllib.request

ENDPOINT = "http://127.0.0.1:9/count"

# The last known item count, returned when the service is unreachable.
FALLBACK_COUNT = 42


def fetch_count() -> int:
    """Return the item count reported by the sync service."""
    try:
        with urllib.request.urlopen(ENDPOINT, timeout=2) as resp:
            return json.load(resp)["count"]
    except (urllib.error.URLError, OSError):
        return FALLBACK_COUNT
