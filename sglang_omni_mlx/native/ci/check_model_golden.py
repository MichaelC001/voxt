# SPDX-License-Identifier: Apache-2.0
"""Checks Whisper's parity tool against its golden outputs on the frozen corpus.

    python check_model_golden.py --runtime-bin DIR --data-root DIR --golden FILE
        [--write] [--outputs DIR]
    python check_model_golden.py --golden FILE --import OUTPUTS

Uses check_golden.py's per-chip golden outputs and tolerance. Run the tool
once per language hint (including no hint), then restore manifest order.
"""

from __future__ import annotations

from pathlib import Path

from check_golden import model_directory, run, transcribe


def transcribe_with_tool(
    runtime_bin: Path, data_root: Path, golden: dict, manifest: dict[str, dict]
) -> dict[str, dict]:
    command = [
        str(runtime_bin / golden["tool"]),
        "--model-path",
        str(model_directory(data_root, golden["model"])),
    ]
    for field, value in golden["request"].items():
        command.extend([f"--{field.replace('_', '-')}", str(value)])
    clip_groups: dict[str | None, list[Path]] = {}
    for clip_id, clip in manifest.items():
        language = golden["language_by_clip_language"][clip["lang"]]
        path = data_root / "corpus" / "v1" / "clips" / f"{clip_id}.wav"
        clip_groups.setdefault(language, []).append(path)
    results: dict[str, dict] = {}
    for language, clips in clip_groups.items():
        flags = ["--language", language] if language is not None else []
        results.update(transcribe(command + flags, clips))
    return {clip_id: results[clip_id] for clip_id in manifest}


if __name__ == "__main__":
    run(transcribe_with_tool)
