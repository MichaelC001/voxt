# VoxtMini's changes to the pinned runtime

This tree is SGLang-Omni's native MLX runtime at the commit in
[`UPSTREAM_PIN`](UPSTREAM_PIN), with the changes below. Keep this list
current when you change the tree; re-apply them when you move the pin.

## Keep the two servers VoxtMini ships

When updating the pin, bring over `qwen3_asr_server` (including its Silero
VAD and Sortformer modes), `whisper_server` and their shared code. Leave
out upstream's Cohere, MOSS, Nemotron, Parakeet and SenseVoice directories,
CMake targets, parity tools, pins, golden files and model-specific CI cases.
At this pin `src/silero_vad/speech_segments.*` belongs only to Cohere, not
to the Silero service or its probe. Check the callers again at the next pin.

Keep the four parity tools enabled by default in `scripts/build_runtime.sh`
for native CI. Only the app's `scripts/build-omni.sh` sets
`OMNI_BUILD_PARITY_TOOLS=OFF`. Check both builds after a refresh, run
`TestOmniPins` in `internal/models`, and keep the golden checks for both
servers: `ci/check_golden.py` for `ci/golden/`, `ci/check_model_golden.py`
for `ci/model_golden/` (Whisper). Both ASR tools emit the same fields per
clip; Whisper groups clips by language hint before running the tool.

## Qwen3-ASR realtime encoder reuse

Adapted the completed-window idea from SGLang-Omni
[#4182](https://github.com/sgl-project/sglang-omni/pull/4182) (`9e6d95f96`).
Keep just one batch of full attention windows per live segment, for its
refreshes, its WebSocket final or an eligible HTTP Final. A job reuses the encoder layers' output
only for the same shape, dtype and byte-identical input **after** convolution
and positional encoding. This catches changed mel floors, reflected tails
and rounding. A new batch size means a miss, not a partial re-encode: that
would change matrix shapes and could change greedy results. The full
convolution (including the last chunk's padding, see upstream #4589), output
projection, prompt and decoder are unchanged. No KV sharing,
token guesses, precision changes or new MLX build.

After positional encoding, reshape the contiguous rows into one batch of
full windows and at most one shorter tail. Only the last chunk can have
unused padding. Keep Swift's credited window length separate from the
number of rows actually retained, even for nonstandard chunk sizes.

For the handoff (inspired by upstream [#4589](https://github.com/sgl-project/sglang-omni/pull/4589)),
`transcription_session.updated` advertises an optional opaque `realtime_session`.
The Go client keeps the socket open during an eligible uncut Final and sends
that identifier once, alongside the complete WAV. It does not wait for more
preview audio. The server holds just a weak reference to the latest socket;
only a matching live first segment can hand off its windows. The handoff
cancels preview work, not the HTTP request. Only the serial model worker
uses the arrays. A cancelled refresh leaves the last completed batch intact.
A missing, displaced or stale session, changed input, or a different batch
shape takes the ordinary full decode. No text, token, or prompt is reused.

This trades a GPU comparison and synchronization for skipping encoder
layers. It won't help clips under 8 s or repeatedly changing inputs. One
segment retains the input (up to 2 MiB) and corresponding output until
replaced or released, independently of MLX's free-buffer cache limit.

On an Apple Silicon Mac, build with `scripts/build_runtime.sh "$out"` and
run `"$out/bin/qwen3_asr_transcribe" --model-path "$model" --check-window-cache`
for each shipped Qwen3-ASR checkpoint. It checks hits and misses across
synthetic mel prefixes, checks row and batch sizes at chunk and window
boundaries and compares every output byte with a fresh encode.
Also replay the same 20 s recording over `/v1/realtime` before and after,
waiting for each preview at the same cuts across 8 and 16 s; compare text
including the final segment. A free-running stream may refresh at different
sample boundaries when the worker finishes sooner.

## The servers' guard (2026-11-14)

The servers listen on a loopback port, which every process on the Mac and
every web page in a browser can reach. `src/common/guard.{h,cpp}`, installed
as civetweb's `begin_request` callback in `asr_service::Serve` (so in every
server binary), checks each request and WebSocket handshake before a handler
sees it:

- `--auth-token-fd FD`: the server reads a token from descriptor `FD` at
  startup (VoxtMini: `0`, the first line of stdin, before the supervisor's
  control lines; never an argument, which `ps` shows to every user, nor an
  environment variable). Every request must then carry
  `Authorization: Bearer <token>` (constant-time compare), else 401. Without
  the flag no token is required (the CI scripts, by hand). A bad descriptor or
  token fails at startup with `--auth-token-fd must …`, before loading the
  model: VoxtMini probes a binary with `--auth-token-fd -1` and runs an older
  one without a token.
- A request with an `Origin` header gets 403, token or not: browsers send one
  with every WebSocket handshake and POST, the owner never does.
- A chunked body gets 411, a `Content-Length` over 64 MiB 413 (`kMaxBodyBytes`;
  `ReadBody` also stops there); refusals close the connection without reading
  the body.
- A realtime WebSocket message over 1 MiB closes the socket
  (`kMaxSocketMessageBytes`; the VAD and diarization streams have their own,
  smaller caps).

`ci/test_guard.sh` builds the guard with the pinned civetweb and a small
server (`tools/guard_server.cpp`) with the system's compilers, no MLX, and
runs `ci/test_guard.py`: it runs on Linux too. `ci/test_server_api.py` tests
the real server.

## The oldest macOS (2026-11-17)

`scripts/build_runtime.sh` builds for `MACOSX_DEPLOYMENT_TARGET` (default
15.0; VoxtMini's `scripts/build-omni.sh` passes `mygo.json`'s minimum): it
installs the MLX wheels for that macOS (`uv pip install --python-platform
aarch64-apple-darwin`, reinstalling `mlx` and `mlx-metal` in case the venv
holds another platform's) and passes `CMAKE_OSX_DEPLOYMENT_TARGET`. Upstream
takes the build host's wheel: on macOS 26 its `mlx.metallib` is Metal 4 and
its libraries need macOS 26.2, so the runtime did not load on macOS 15
(VoxtMini issue #162).

## civetweb past v1.16

`CMakeLists.txt` pins civetweb to master `d110e87` (v1.16 + 270 commits;
civetweb has made no release since v1.16, 2023). It contains the fix of
CVE-2025-55763 (a heap overflow in the directory URI redirect of releases
1.14 to 1.16: PR #1347, merged as `c584455`) and of the WebSocket payload's
allocation (`d110e87`). Not the next commit, `588860e` (it does
not compile). The guard refuses chunked bodies itself, which that commit's
chunked-and-length check was about.

## Earlier

- `--cache-limit-mb` (`qwen3_asr_server`): MLX's buffer cache limit within a
  request (VoxtMini's docs/behavior.md 3.5a).

## Startup notifications

`asr_service::Serve` waits on the same condition variable for model load
and stop, rather than polling every 20 ms. The first stop wins, including
before the loader finishes. The detached listeners share ownership of the
state in case `Serve` returns on a bind failure. Run
`python3 ci/check_startup.py "$out/bin/qwen3_asr_server"` to check shutdown
and EOF with the loader blocked on a FIFO instead of a real checkpoint.

Qwen3-ASR also starts the CPU-only tokenizer while its MLX worker loads
weights. The task owns a copy of the checkpoint path. The model stays on
its original worker thread and is constructed before the tokenizer future
is consumed, so model errors still take precedence. The server reports
ready only after both succeed. The standard library may defer the tokenizer
when a worker is unavailable. No extra task runs during decoding.

## Added-token lookup

The tokenizer indexes added tokens by their first raw byte. Stable longest-first
ordering keeps the original tie break, before NFC normalization and BPE. Empty
added tokens are rejected because matching one cannot advance the input.
Run `python3 ci/check_tokenizer.py "$out/bin/qwen3_asr_transcribe"` (Python 3.10+)
from the native directory. The fixture covers both checkpoint formats and
needs no downloaded weights.
