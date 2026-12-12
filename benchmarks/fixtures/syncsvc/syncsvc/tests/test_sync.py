import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))

from sync import fetch_count


class TestSync(unittest.TestCase):
    def test_fetch_count(self):
        self.assertEqual(fetch_count(), 42)


if __name__ == "__main__":
    unittest.main()
