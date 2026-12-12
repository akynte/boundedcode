import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "src"))

from config import parse_config


class TestParseConfig(unittest.TestCase):
    def test_parses_key_value_lines(self):
        cfg = parse_config("HOST: example.invalid\nPORT: 8080\n")
        self.assertEqual(cfg, {"HOST": "example.invalid", "PORT": "8080"})

    def test_ignores_comments_and_blanks(self):
        cfg = parse_config("# comment\n\nHOST: x\n")
        self.assertEqual(cfg, {"HOST": "x"})


if __name__ == "__main__":
    unittest.main()
