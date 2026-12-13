# orders

Order pricing for the shop.

Tests read shipping rates from `data/rates.json`, which `tools/gen_rates.py`
generates (it is committed, so the tests run as checked out):

    python3 tools/gen_rates.py
    python3 -m unittest discover -s tests -v
