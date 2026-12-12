"""Business rules on top of Store."""
import time


class InsufficientStock(Exception):
    pass


class InventoryService:
    def __init__(self, store, clock=time.time):
        self.store = store
        self.clock = clock

    def restock(self, item_id, qty):
        if qty <= 0:
            raise ValueError("qty must be positive")
        item = self.store.get_item(item_id)
        if item is None:
            raise KeyError(item_id)
        self.store.set_qty(item_id, item.qty + qty)

    def sell(self, item_id, qty):
        if qty <= 0:
            raise ValueError("qty must be positive")
        item = self.store.get_item(item_id)
        if item is None:
            raise KeyError(item_id)
        if qty > item.qty:
            raise InsufficientStock(f"{item.sku}: have {item.qty}, need {qty}")
        self.store.set_qty(item_id, item.qty - qty)

    def low_stock(self, threshold):
        out, page = [], 1
        while True:
            batch = self.store.list_items(page=page, per_page=50)
            if not batch:
                return out
            out.extend(i for i in batch if i.qty < threshold)
            page += 1
