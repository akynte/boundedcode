import io

from invkit import InventoryService, InsufficientStock, Store
from invkit.cli import main


def make():
    s = Store()
    a = s.add_item("A1", "Blue Pen", 10, 150)
    b = s.add_item("B2", "Red Pen", 2, 175)
    return s, a, b


def test_add_and_get():
    s, a, _ = make()
    assert s.get_item(a).name == "Blue Pen"


def test_search_simple():
    s, _, _ = make()
    assert [i.sku for i in s.search_items("pen")] == ["A1", "B2"]


def test_sell_and_insufficient():
    s, a, b = make()
    svc = InventoryService(s)
    svc.sell(a, 3)
    assert s.get_item(a).qty == 7
    try:
        svc.sell(b, 5)
    except InsufficientStock:
        pass
    else:
        raise AssertionError("expected InsufficientStock")


def test_cli_add_search(tmp_path):
    db = str(tmp_path / "t.db")
    out = io.StringIO()
    assert main(["--db", db, "add", "Z9", "Stapler", "4", "$3.50"], out=out) == 0
    out = io.StringIO()
    main(["--db", db, "search", "stap"], out=out)
    assert out.getvalue().strip() == "Z9\tStapler\t4"
