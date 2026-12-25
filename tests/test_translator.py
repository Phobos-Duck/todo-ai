import importlib.util
import json
import pathlib
import unittest
from unittest.mock import patch

ROOT = pathlib.Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location("taskflow_translator", ROOT / "translator.py")
translator = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(translator)


class FakeResponse:
    def __init__(self, payload):
        self.payload = payload

    def __enter__(self):
        return self

    def __exit__(self, *_args):
        return False

    def read(self):
        return json.dumps(self.payload).encode("utf-8")


def fake_ollama(request, timeout=None):
    body = json.loads(request.data.decode("utf-8"))
    source = json.loads(body["messages"][1]["content"])
    translated = [
        {"title": f"{body['model']} translated", "comment": "" if not task["comment"] else "Translated context"}
        for task in source["tasks"]
    ]
    return FakeResponse({"message": {"content": json.dumps({"translated": translated})}})


class TranslationPairsTest(unittest.TestCase):
    def test_all_six_directions_are_sent_to_ollama(self):
        pairs = [("ru", "en"), ("ru", "de"), ("en", "ru"), ("en", "de"), ("de", "ru"), ("de", "en")]
        for source, target in pairs:
            with self.subTest(source=source, target=target), patch.object(translator.urllib.request, "urlopen", side_effect=fake_ollama):
                result = translator.translate_batch([{"title": "Title", "comment": "Context"}], source, target)
                self.assertEqual(len(result), 1)
                self.assertEqual(result[0]["comment"], "Translated context")

    def test_empty_comment_remains_empty(self):
        with patch.object(translator.urllib.request, "urlopen", side_effect=fake_ollama):
            result = translator.translate_batch([{"title": "Title", "comment": ""}], "ru", "en")
            self.assertEqual(result[0]["comment"], "")


if __name__ == "__main__":
    unittest.main()
