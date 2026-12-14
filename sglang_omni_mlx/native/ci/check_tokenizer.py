"""Check added-token matching with a synthetic checkpoint, without weights."""

import json
import subprocess
import sys
import tempfile
from pathlib import Path


def check(binary: str) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "vocab.json").write_text('{"x":0}')
        (root / "merges.txt").write_text("")
        tokens = ["<a", "<a>", "<a>", "你", "你好", "<a><b>"]
        rules = [dict(id=i, content=text, special=True) for i, text in enumerate(tokens, 1)]
        cases = {
            "": [],
            "x<a>x": [0, 2, 0],
            "<a><b><a><a": [6, 2, 1],
            "你好你x": [5, 4, 0],
            "<a>" * 300: [2] * 300,
        }
        inputs = root / "cases.jsonl"
        inputs.write_text("".join(json.dumps(text) + "\n" for text in cases))
        for config in ({"added_tokens_decoder": {str(r["id"]): r for r in rules}}, {}):
            (root / "tokenizer_config.json").write_text(json.dumps(config))
            (root / "tokenizer.json").write_text(json.dumps({"added_tokens": rules}))
            lines = subprocess.check_output(
                [binary, "--model-path", tmp, "--encode-lines", str(inputs)], text=True
            ).splitlines()
            for (text, ids), line in zip(cases.items(), lines, strict=True):
                result = json.loads(line)
                assert result["ids"] == ids and result["decoded"] == text, result


if __name__ == "__main__":
    check(sys.argv[1])
