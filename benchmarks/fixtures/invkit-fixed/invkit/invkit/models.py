from dataclasses import dataclass


@dataclass
class Item:
    id: int
    sku: str
    name: str
    qty: int
    price_cents: int
