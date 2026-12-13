"""Put each project's packages on the import path when pytest runs from the root.

The verification preset runs pytest once from the repository root, so every
test file is collected in one process. A test's own project is normally on
its import path through the project's virtual environment or its own pytest
run; at the root it is not, so the directories of the projects whose tests
are collected are added here.
"""

from __future__ import annotations

import sys
from pathlib import Path

_ROOT = Path(__file__).resolve().parent

# Project source directories, relative to the repository root: the package a
# collected test imports lives in one of these.
_PROJECT_DIRS = (
    "adapters/openhands/python/src",
    "benchmarks/fixtures/invkit-app/invkit",
    "benchmarks/fixtures/langs/py-orders",
    "benchmarks/fixtures/poly-shop/shop/py",
    "benchmarks/fixtures/polyglot/py-inventory",
    "benchmarks/fixtures/security/sec-app",
    "internal/ecosystem/testdata/polyglot/ml",
)

for _dir in _PROJECT_DIRS:
    sys.path.insert(0, str(_ROOT / _dir))
