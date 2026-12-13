"""Command line: python -m invkit.cli --db PATH <command> ..."""
import argparse
import sys

from .parsing import parse_price, parse_quantity
from .service import InsufficientStock, InventoryService
from .storage import Store


def main(argv=None, out=sys.stdout):
    p = argparse.ArgumentParser(prog="invkit")
    p.add_argument("--db", default="invkit.db")
    sub = p.add_subparsers(dest="cmd", required=True)
    a = sub.add_parser("add"); a.add_argument("sku"); a.add_argument("name"); a.add_argument("qty"); a.add_argument("price")
    s = sub.add_parser("search"); s.add_argument("fragment")
    sl = sub.add_parser("sell"); sl.add_argument("sku"); sl.add_argument("qty")
    sub.add_parser("list")
    args = p.parse_args(argv)
    store = Store(args.db)
    svc = InventoryService(store)
    try:
        if args.cmd == "add":
            iid = store.add_item(args.sku, args.name, parse_quantity(args.qty), parse_price(args.price))
            print(f"added {iid}", file=out)
        elif args.cmd == "search":
            for i in store.search_items(args.fragment):
                print(f"{i.sku}\t{i.name}\t{i.qty}", file=out)
        elif args.cmd == "list":
            page = 1
            while True:
                items = store.list_items(page=page)
                if not items:
                    break
                for i in items:
                    print(f"{i.sku}\t{i.name}\t{i.qty}\t{i.price_cents}", file=out)
                page += 1
        elif args.cmd == "sell":
            item = store.get_by_sku(args.sku)
            if item is None:
                print(f"unknown sku {args.sku}", file=out); return 2
            try:
                svc.sell(item.id, parse_quantity(args.qty))
            except InsufficientStock as e:
                print(f"error: {e}", file=out); return 1
            print("ok", file=out)
    finally:
        store.close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
