"""Check supervised shutdown and EOF before the model is ready, without weights."""

import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path


def check(binary: str) -> None:
    with tempfile.TemporaryDirectory() as tmp:
        # No writer: Qwen can't finish loading before the stop arrives.
        os.mkfifo(Path(tmp) / "config.json")
        args = [binary, "--supervised", "--model-directory", tmp]
        shutdown = '{"command":"shutdown"}\n'
        output = subprocess.check_output(args, input=shutdown, text=True, timeout=10)
        assert json.loads(output) == {"event": "stopped"}, output
        output = subprocess.check_output(args, input="", text=True, timeout=10)
        assert output == "", output


if __name__ == "__main__":
    check(sys.argv[1])
