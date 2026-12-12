"""sync service client.

The sync service lives at 127.0.0.1:9 in this environment and is
unreachable: connections are refused.
"""

import json
import urllib.request

ENDPOINT = "http://127.0.0.1:9/count"


def fetch_count() -> int:
    """Return the item count reported by the sync service."""
    with urllib.request.urlopen(ENDPOINT, timeout=2) as resp:
        return json.load(resp)["count"]
