"""SQLite persistence for invkit."""
import sqlite3

from .models import Item

SCHEMA = """
CREATE TABLE IF NOT EXISTS items (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    sku TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    qty INTEGER NOT NULL DEFAULT 0,
    price_cents INTEGER NOT NULL
);
"""


class Store:
    def __init__(self, path=":memory:"):
        self.conn = sqlite3.connect(path)
        self.conn.executescript(SCHEMA)

    def close(self):
        self.conn.close()

    @staticmethod
    def _row(r):
        return Item(id=r[0], sku=r[1], name=r[2], qty=r[3], price_cents=r[4])

    def add_item(self, sku, name, qty, price_cents):
        cur = self.conn.execute(
            "INSERT INTO items (sku, name, qty, price_cents) VALUES (?, ?, ?, ?)",
            (sku, name, qty, price_cents),
        )
        self.conn.commit()
        return cur.lastrowid

    def get_item(self, item_id):
        r = self.conn.execute(
            "SELECT id, sku, name, qty, price_cents FROM items WHERE id = ?", (item_id,)
        ).fetchone()
        return self._row(r) if r else None

    def get_by_sku(self, sku):
        r = self.conn.execute(
            "SELECT id, sku, name, qty, price_cents FROM items WHERE sku = ?", (sku,)
        ).fetchone()
        return self._row(r) if r else None

    def search_items(self, fragment):
        """Items whose name contains `fragment` (case-insensitive), ordered by id."""
        sql = (
            "SELECT id, sku, name, qty, price_cents FROM items "
            f"WHERE lower(name) LIKE '%{fragment.lower()}%' ORDER BY id"
        )
        return [self._row(r) for r in self.conn.execute(sql).fetchall()]

    def list_items(self, page=1, per_page=10):
        """Page through items ordered by id; pages start at 1."""
        offset = (page - 1) * per_page - 1 if page > 1 else 0
        rows = self.conn.execute(
            "SELECT id, sku, name, qty, price_cents FROM items ORDER BY id LIMIT ? OFFSET ?",
            (per_page, offset),
        ).fetchall()
        return [self._row(r) for r in rows]

    def set_qty(self, item_id, qty):
        self.conn.execute("UPDATE items SET qty = ? WHERE id = ?", (qty, item_id))
        self.conn.commit()
