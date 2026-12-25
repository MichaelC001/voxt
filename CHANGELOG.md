# Changelog

All notable changes to VoxtMini. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org/). Each version's section is what the update window and actnow.dev show: English first, then the same in Chinese under `### 中文`, with `####` headings below it (docs/release.md, "Publishing a version"; `scripts/actnow-publish.sh` splits the notes at the first Chinese heading).

## [Unreleased]

## [0.1.2] - 2026-12-25

### Changed

- **Prompts:** Transcribe, Translate and Rewrite now show the whole prompt that is sent to the language model, read-only. Click **Edit** to change it layer by layer: the role, the clean-up rules, structure or format, and the task. Each layer has its own reset, and existing custom prompts keep working. The input and output rules, your dictionary and App enhancement's scene are still added by VoxtMini.

### Fixed

- With Chinese as the main language, clean-up could write a different time from the one spoken: “下午三点四十” (3:40 pm) became 14:30. Clock times now stay as spoken.

### 中文

#### 变更

- **提示词：** 转录、翻译和转写页现在直接显示发给语言模型的完整提示词，默认只读。点“编辑”后可以逐层修改：角色、清理规则、结构或格式、任务；每一层可以单独恢复默认，以前自定义的提示词继续有效。输入说明、输出格式、词典和应用增强的场景仍由 VoxtMini 自动加上。

#### 修复

- 主要语言是中文时，整理可能把时间写错，例如把“下午三点四十”写成 14:30。现在时间照说的原样保留。

## [0.1.1] - 2026-12-24

### Added

- Added [Rapid-MLX](https://github.com/raullenchai/Rapid-MLX) (`rapid-mlx`, `http://127.0.0.1:8000/v1`, key optional) as a local OpenAI-compatible language server preset in **Models → Remote services** (#171).

### Changed

- Buttons, text fields, menus, cards and dialogs have larger, consistent rounded corners.

### Fixed

- Apple Intelligence is now explicitly reminded to clean up dictated questions and keep the original languages when using Transcribe.
- With shortcuts such as fn ⇧ or fn ⌃, pressing fn alone switches the input source again. VoxtMini takes fn over only when fn alone is a shortcut.
- A shortcut of fn and a key, such as fn Space, no longer fires on the key alone or keeps it from typing.

### 中文

#### 新增

- 在 **模型 → 远程服务** 中新增本机 OpenAI 兼容语言模型预设 [Rapid-MLX](https://github.com/raullenchai/Rapid-MLX)（`rapid-mlx`，`http://127.0.0.1:8000/v1`，免密钥）（#171）。

#### 变更

- 按钮、输入框、菜单、卡片和对话框统一采用更大的圆角。

#### 修复

- 使用 Apple 智能整理转录时，提醒模型保留听写中的问句和原有语言。
- 使用 fn ⇧、fn ⌃ 等组合快捷键时，单按 fn 可以照常切换输入法；只有把单按 fn 设为快捷键时，VoxtMini 才会接管 fn。
- fn 加普通键的快捷键（如 fn 空格）不再被单按该键触发，也不会再妨碍该键正常输入。

## [0.1.0] - 2026-12-15

### Changed

- First stable release of VoxtMini, a local-first macOS voice input app for Transcribe, Translate, Rewrite, App enhancement, Dictionary, History, Apple on-device models, optional remote services, and MCP/external triggering.
- Smoothed floating overlay animations: live dictation text now glides continuously without snapping or flickering, the answer card stays steady while streaming LLM output, and the blurred backdrop stays synchronized with window transitions.
- Stable builds check the stable release channel by default; turn on **Beta updates** in **Settings → About** at any time to receive future beta builds.

### 中文

#### 变更

- VoxtMini 首个正式版发布：面向 macOS 的本地优先语音输入应用，完整支持转录、翻译、转写、应用增强、词典、历史记录、Apple 端侧模型、可选远程服务及 MCP / 外部触发。
- 优化底部浮窗与结果卡片的动效流畅度：唤醒后实时文本改为连续平滑滚动，不再跳动闪烁；流式输出 LLM 结果与卡片展开过程中界面和毛玻璃背景保持同步稳定。
- 正式版默认仅接收正式版更新；如需抢先体验后续测试版，可在 **设置 → 关于** 中开启「Beta 更新」。

## [0.1.0-beta.17] - 2026-12-15

### Fixed

- Fixed a crash that could occur when background updates continued while the main window was out of sight. Hidden and minimized windows now catch up when reopened, without interrupting dictation, shortcuts or the overlay.

### 中文

#### 修复

- 修复主窗口不可见时，后台持续更新可能导致的闪退。窗口隐藏或最小化后，重新打开即可看到最新状态，不影响听写、快捷键和浮窗。

## [0.1.0-beta.16] - 2026-12-14

### Changed

- The menu bar and Dock icons can now be hidden independently. If you hide both and keep VoxtMini running, open it again from Finder or Spotlight to bring back the window.
- Dialogs and drawers open and close over a blurred background. Switching pages, settings and tabs uses a short fade. The effects respect Reduce Motion and Reduce Transparency.
- Large dictionaries and long histories take less work to load. Long recordings and retries use less memory, and the local Qwen3-ASR model starts faster.

### Fixed

- When a trigger requires a specific microphone, stopping early no longer lets audio from a fallback microphone reach recognition or history.
- Stopping a long recording no longer keeps an unusable speech preview open. Cancelling before insertion prevents a late paste.
- History keeps the selected entry and follow-up draft while loading more results. Finishing a recording retry while moving the recordings folder no longer leaves a temporary copy behind.

### 中文

#### 变更

- 菜单栏和程序坞图标可以分别关闭。两个图标都隐藏且应用在后台运行时，从访达或聚焦搜索重新打开 VoxtMini 即可显示主窗口。
- 弹窗和抽屉展开、收起时，背景随之模糊、变暗。切换页面、设置分类和标签时内容轻柔淡入，并遵循减少动态效果和降低透明度的设置。
- 优化大型词典和历史记录的加载，降低长录音和重试时的内存占用，加快本地 Qwen3-ASR 模型启动。

#### 修复

- 外部触发器要求严格使用指定麦克风时，即使提前停止录音，也不会把备用麦克风的音频送去识别或写入历史记录。
- 长录音停止后及时关闭无法复用的实时预览。插入前取消，不会再延迟粘贴。
- 历史记录分页加载时保留选中项和追问草稿。重试识别期间迁移录音目录，成功后不再遗留临时录音。

## [0.1.0-beta.15] - 2026-12-13

### Fixed

- The sidebar no longer shows a white card behind each item, and the spacing between its sections is back to what it was; the chosen item keeps its grey under the pointer instead of turning into a white (or black) bar.
- **Settings → Overlay style**: the preview shows the desktop picture again instead of a dark fill, and scales with the window.
- Pages, side panels and lists keep their scroll position when something changes, including the constant refreshes while “Try it” records and every minute on History; open menus stay open and typing in a search field (with an input method too) is no longer interrupted.
- Resizing the window is smoother: the window is only rearranged when its layout actually changes.
- Clicking a row in History, or a line in the logs, no longer draws a focus ring or covers the row below it; ⌘C and Delete still act on the row you clicked.
- With the sidebar showing icons only, the notifications popover sits where it did before, clear of its button.
- One notification shows at a time again: a new one takes the place of the one showing.
- Clicking a button no longer takes the keyboard away from where you were typing or choosing, as in other Mac apps.

### 中文

#### 修复

- 侧栏每一项后面不再出现白色卡片，分组之间的间距恢复原样；选中项在指针悬停时保持灰色，不再变成白色（或黑色）的长条。
- **设置 → 浮窗样式**：预览重新显示桌面图片，不再被深色铺满，并会随窗口缩放。
- 页面、侧面板和列表在内容变化时保持滚动位置，包括“试一试”录音时的持续刷新和历史页每分钟的刷新；打开的菜单不会被关掉，在搜索框里输入（包括使用输入法时）也不会被打断。
- 调整窗口大小更流畅：只在布局真正需要变化时才重新排布。
- 在历史页或日志页点击一行后，不再出现焦点框，也不会盖住下一行；⌘C 和删除键仍作用于你点的那一行。
- 只显示图标时，通知弹层回到原来的位置，不再压住它的按钮。
- 恢复一次只显示一条提示：新的提示会替换正在显示的那条。
- 点击按钮不再抢走你正在输入或选择的位置的键盘焦点，与其他 Mac 应用一致。

## [0.1.0-beta.14] - 2026-12-10

### Added

- **Full Spanish (`Español`) interface**: VoxtMini now speaks Spanish alongside English, Simplified Chinese, and Japanese. It follows macOS's language or can be selected in **Settings → General**, covering navigation, shortcut presets, model cards, dialogs, and system prompts.

### Changed

- Upgraded the UI rendering architecture for smoother scrolling, crisper text layout, and faster responsiveness across views.
- Adopted a more compact in-app **Send Feedback** dialog.

### Fixed

- Fixed an issue where passive offline MCP probes from AI assistants could inadvertently wake or relaunch VoxtMini, and guarded against unmounted data folders.

### 中文

#### 新增

- **完整西班牙语（Español）界面**：除 English、简体中文和日本語外，现已新增完整西班牙语界面，支持跟随系统语言或在 **设置 → 通用** 中切换，覆盖全部页面、快捷键预设、模型卡片与提示文案。

#### 变更

- 升级界面渲染架构与响应流畅度，优化列表滚动定位与文本排版表现。
- 采用更紧凑的新版应用内反馈弹窗。

#### 修复

- 修复 AI 助手离线探针误唤醒应用的问题，并加强未挂载数据目录的防护处理。

## [0.1.0-beta.13] - 2026-12-08

### Added

- External trigger CLI (`voxtmini-ctl`) now exposes `voxtmini-ctl focus [--json]` to query whether the frontmost app has an editable text input focus (`pid`, `app`, `bundle_id`, `role`, `subrole`, `editable`), and `trigger ... --action start --json` includes the trigger-time `focus` snapshot (#166).

### Fixed

- Recording sessions now wait for the microphone's first audio frame before resolving and cold-loading local speech, VAD, and language models, preventing multi-gigabyte MLX loads from stalling Core Audio initialization and dropping opening words on a cold start.

### 中文

#### 新增

- 外部触发命令行工具新增 `voxtmini-ctl focus [--json]`，可只读查询当前前台应用是否具有可编辑文本焦点（`pid`、`app`、`bundle_id`、`role`、`subrole`、`editable`），同时 `trigger ... --action start --json` 也会附带触发瞬间的 `focus` 快照（#166）。

#### 修复

- 录音会话现改为在麦克风产出首帧音频后再解析并冷加载本地语音、VAD 和语言模型，避免冷启动时数 GB 的 MLX 模型同时加载阻塞 Core Audio 初始化而丢失开头的话。

## [0.1.0-beta.12] - 2026-11-30

### Fixed

- Fixed a helper crash (`NSInternalInconsistencyException` in `AVAudioNode.installTap`) when switching to an explicit non-default microphone whose channel count differs from the system default input (e.g. a 1-channel USB mic while the default is 2-channel): `installTap` now uses `format: nil` to bind the live hardware format, prefers `inputFormat(forBus: 0)`, and syncs the resampler if the live buffer format changes (#164, #165).

### 中文

#### 修复

- 修复切换到与系统默认输入声道数不同的非默认麦克风（例如系统默认 2 声道、指定 1 声道 USB 麦克风）时辅助进程崩溃的问题（`AVAudioNode.installTap` 抛出 `NSInternalInconsistencyException`）：`installTap` 改为传入 `format: nil` 自动匹配硬件真实格式，优先读取 `inputFormat(forBus: 0)`，并在回调中按真实音频格式同步更新重采样器（#164、#165）。

## [0.1.0-beta.11] - 2026-11-30

### Fixed

- Fixed an infinite `AVAudioEngine` restart loop (0 audio frames) when explicitly selecting a non-default microphone (such as a 1-channel USB mic): the helper now skips setting `CurrentDevice` when the chosen mic is already the system default, reconfigures the active engine in place on `AVAudioEngineConfigurationChange` instead of rebuilding it, and caps repeated zero-frame configuration changes (#164).

### 中文

#### 修复

- 修复手动指定非默认麦克风（如单声道 USB 麦克风）时触发 `AVAudioEngine` 无限重启循环导致录不到音频的问题：辅助进程在所选麦克风已是系统默认设备时不再重复设置 `CurrentDevice`，收到 `AVAudioEngineConfigurationChange` 时改为原地重新配置当前引擎，并对连续无音频帧的配置变更设置上限（#164）。

## [0.1.0-beta.10] - 2026-11-27

### Added

- Google Gemini speech recognition now supports non-streaming `generateContent` models (such as `gemini-4-hydrogen` and `gemini-4-neon`) in addition to Gemini Live WebSocket models (`gemini-3.5-transcribe-live`), routing automatically by model name or endpoint.
- OpenAI Transcribe now supports OpenAI Realtime WebSocket streaming transcription: entering a `wss://`/`ws://` or `…/realtime` endpoint streams live audio (resampled 16→24 kHz PCM16) with live preview deltas and supports custom/local Realtime gateways (`ws://` guarded by `privnet`), while keeping existing HTTP upload transcription unchanged.

### 中文

#### 新增

- Google Gemini 语音识别现已支持非流式 `generateContent` 模型（如 `gemini-4-hydrogen`、`gemini-4-neon`），与 Gemini Live WebSocket 模型（`gemini-3.5-transcribe-live`）并存，根据模型名称或接口地址自动路由。
- OpenAI Transcribe 现已支持 OpenAI Realtime WebSocket 流式转录：填写 `wss://`/`ws://` 或包含 `/realtime` 的端点时自动切换为实时流式转录（16→24 kHz PCM16 重采样、实时预览增量更新），支持自建/局域网兼容网关（`ws://` 受私有网络规则保护），同时保持原有 HTTP 上传转录完全不变。

## [0.1.0-beta.9] - 2026-11-26

### Added

- **MCP server & External trigger** (**Settings → Integrations**, off by default): local Unix-socket MCP server (`voxtmini-ctl mcp`) with granular permissions (read, manage dictionary/history/rules, local/remote models, trigger sessions), in-app approval prompts, SQLite audit records, one-click setup for Codex / Claude / Cursor / WorkBuddy and embedded `SKILL.md`; plus external trigger via `voxtmini://trigger/*` URLs or `voxtmini-ctl trigger` with per-session microphone selection.

### Changed

- Models and Settings → Storage: models other ActNow apps use too say “Shared across ActNow” instead of naming the apps.
- App framework updated to ActNow's v0.10.0-actnow.4 (based on upstream 0.10.0).

### 中文

#### 新增

- **MCP 服务与外部触发**（**设置 → 开发与集成**，默认关闭）：提供本机 Unix 套接字 MCP 服务（`voxtmini-ctl mcp`），支持分级权限（只读、管理词典/历史/规则、调用本地/远程模型、触发录音会话）、应用内授权确认弹窗、SQLite 审计记录、Codex / Claude / Cursor / WorkBuddy 一键配置与内置 `SKILL.md`；同时支持通过 `voxtmini://trigger/*` 链接或 `voxtmini-ctl trigger` 外部触发录音并指定本次会话使用的麦克风。

#### 变更

- 模型和 设置 → 存储：其他 ActNow App 也在用的模型显示“ActNow 共用”，不再列出这些 App 的名字。
- 应用框架换成 ActNow 维护的 v0.10.0-actnow.4（基于上游 0.10.0）。

## [0.1.0-beta.8] - 2026-11-17

### Fixed

- Local models work on macOS 15 again: the speech runtime was built for macOS 26 only, so on macOS 15 every local speech model failed to start ("language version 4.0 which is not supported on this OS"). Releases are now checked so that nothing in them needs a newer macOS than 15.0. If this ever happens again, VoxtMini says that this build does not support the Mac's macOS version.

### 中文

#### 修复

- 修复 macOS 15 上本地模型无法使用：语音运行时此前只为 macOS 26 构建，在 macOS 15 上所有本地语音模型都无法启动（"language version 4.0 which is not supported on this OS"）。现在每次发布都会检查，确保其中没有任何部分需要高于 macOS 15.0 的系统。万一再发生这种情况，VoxtMini 会提示这个版本不支持这台 Mac 的 macOS 版本。

## [0.1.0-beta.7] - 2026-11-17

### Added

- **Send Feedback**: a window of its own to send a problem, a suggestion or a question to actnow.dev from the app, with screenshots or a screen recording (previewed in the window) and, if you want, diagnostics you can look at before sending (versions, models, settings, recent log lines and the last crash, without what you said or wrote, keys, names or addresses). Replies show in the app and by email; **Settings → Feedback** lists what you sent. Feedback written offline is sent once you are online. **Help → Send Feedback**, the menu bar and the command palette open it; GitHub issues still work.
- **Report this problem** beside a failed dictation (History), a failed try, the helper's card, a model whose download failed and a history that could not be read, and the crash card's **Send feedback**: the feedback window opens with an error report (the error, where it happened, your last few actions by name and the log lines of that moment, without what you said or wrote), which you can leave out.

### 中文

#### 新增

- **发送反馈**：一个独立的窗口，在 App 里把问题、建议或提问发到 actnow.dev，可以附截图或录屏（在窗口里预览）；也可以附上诊断信息（版本、模型、设置、最近的日志和上次崩溃记录，不含你说的话和写的文字、密钥、名字和地址），发送前能先查看。回复会显示在 App 里，也会发到邮箱；**设置 → 反馈**列出你发过的反馈。离线时写的反馈会在联网后发出。**帮助 → 发送反馈**、菜单栏和命令面板都能打开它；GitHub issue 仍然可用。
- **报告此问题**：听写失败（历史记录）、试一试失败、辅助进程卡片、模型下载失败、历史记录读不出来时旁边都有这个链接，崩溃卡片上的**发送反馈**也一样：点它打开反馈窗口，带上一份错误报告（错误、出错的位置、你最近几步操作的名称和当时的日志，不含你说的话和写的文字），你也可以不附。

## [0.1.0-beta.6] - 2026-11-16

### Fixed

- Fixed a crash when logs contained malformed links: a link VoxtMini could not read (such as one with a broken `%` escape) in what it writes to its log could make it quit. Such links are now logged safely, with any password or key in them still hidden.

### 中文

#### 修复

- 修复日志里出现格式错误的链接时闪退：写入日志的内容中如果有 VoxtMini 无法解析的链接（例如带错误的 `%` 转义），可能导致 VoxtMini 退出。现在这类链接会被安全地记录，其中的密码和密钥仍会隐藏。

## [0.1.0-beta.5] - 2026-11-15

### Added

- Remote model services on your own network: an endpoint may use plain `http://` (`ws://` for streaming) to a LAN or Tailscale address (for example `http://100.88.1.2:3425/v1`) or a host name on it, not only to this Mac. A host name is checked when connecting: if it points to a public address, nothing is sent. The setup dialog notes that such a connection is not encrypted. If macOS blocks it, the error asks you to allow VoxtMini under System Settings → Privacy & Security → Local Network.

### 中文

#### 新增

- 可以使用你自己网络中的远程模型服务：Endpoint 可以用明文 `http://`（流式为 `ws://`）连到局域网或 Tailscale 地址（例如 `http://100.88.1.2:3425/v1`）或其中的主机名，不再只限本机。主机名在连接时检查：指向公网地址时不会发送任何内容。设置对话框会提示这种连接未加密。如果 macOS 阻止连接，错误会提示你在“系统设置 → 隐私与安全性 → 本地网络”中允许 VoxtMini。

## [0.1.0-beta.4] - 2026-11-15

### Changed

- The floating overlay changes size smoothly (live text growing, the answer card, a notice) instead of jumping; with Reduce motion on it changes at once.
- While the microphone or a model is getting ready, the overlay shows a turning hourglass instead of a line of text.

### Fixed

- The first dictation after VoxtMini opened could stay on "Starting the microphone" while the speech models were still loading, end with nothing, and play two sounds. Recording now starts at once; if the microphone has not started when you stop (or after 12 s), VoxtMini says so with one sound. While macOS asks for the microphone, the overlay says so.
- A microphone that started after its dictation had already ended stayed in use until VoxtMini quit.

### 中文

#### 变更

- 浮窗改变大小（实时文字变长、答案卡片、提示）时平滑过渡，不再跳变；打开“减弱动态效果”时直接变化。
- 麦克风或模型准备时，浮窗显示转动的沙漏，不再显示一行文字。

#### 修复

- VoxtMini 打开后的第一次听写，在语音模型还在加载时可能一直停在“正在启动麦克风”，结束时什么也没有，还响两声。现在录音立即开始；结束时（或 12 秒后）麦克风还没启动，会提示一次并只响一声。macOS 询问麦克风权限时，浮窗会说明。
- 听写已经结束后才启动的麦克风，会一直被占用到 VoxtMini 退出。

## [0.1.0-beta.3] - 2026-11-14

### Added

- **Remote models, by your choice**: set up remote speech and language services on the Models page (OpenAI, Doubao, Alibaba Cloud, Gemini Live, StepFun, Z.ai, Xiaomi MiMo; Anthropic, Gemini, DeepSeek, OpenRouter and others; Ollama, LM Studio and oMLX on your Mac) and choose one on a feature's page. Only that feature sends its audio or text, and only to that service; "Automatic" is always a local model. Keys stay in the Keychain and can be shared with the other ActNow apps. OpenAI-style services can use the Responses API, and Rewrite can search the web.
- **Apple Speech and Apple Intelligence** as local models, with nothing to download (on this Mac only; Apple Intelligence needs macOS 26).
- **One Models page** for speech and language models, local and remote, with filters; models can be hidden. More local models, marked experimental: Whisper large-v3-turbo, large-v3 and small (no live text), Qwen3-ASR 1.7B 6-bit, Gemma 4, Qwen3.5 9B, Ministral 3, LFM2 and others.
- **Dictionary**: categories, how often each term was used, terms limited to an App enhancement group, and the corrections it made shown in the history.
- **History**: play an entry's recording; ask follow-up questions about an entry, answered by Rewrite's model and kept with it.
- **Shortcuts**: mouse buttons, and presets (fn included); Space starts a follow-up while Rewrite's answer card shows.
- **Output and recording**: keep the result on the clipboard (on by default), Escape cancels a recording (on), show live text (on), and a voice end command (off): say "over", 完毕 or 以上 and pause to stop.
- **Show icon in Dock** (off by default); closing the window keeps VoxtMini running with either icon.
- Notifications when a download finishes or fails while the window is not in front; a Microphone submenu in the menu bar; reorder microphones by dragging them.
- Announcements from actnow.dev, shown once as notifications.
- **One editable prompt per feature**, in place of "Your rules": Transcribe's clean-up, Translate and Rewrite each show their prompt, to change as you like, with variables to insert and Reset to default. The input, the dictionary, App enhancement's scene and the output format stay VoxtMini's (see "Show the full prompt"). Rules you had written are kept, added to the end of the prompt.
- **Settings per model**, from a model's ⋯ menu on the Models page: only the knobs that model has (Thinking, temperature, top-p, top-k, min-p, repetition penalty, maximum output; a main-language hint for speech models); empty keeps VoxtMini's tuned values. Compact model cards.
- A self-check of the network, disk and Keychain under Settings → About, with a proxy connection test; a crash report is offered at the next start.

### Changed

- **Languages**: English, Chinese and Japanese. Chinese results are always in Simplified characters (any Traditional characters a model writes are converted); Japanese text is never altered. Models that do not know the three were removed.
- Shorter text everywhere: explanations moved behind ⓘ; a smaller Settings window.
- The Speech Recognition permission is asked for only when a feature uses Apple Speech.
- VoxtMini now lives in the former Voxt repository on GitHub (hehehai/VoxtMini); Voxt's history ends at the tag `voxt-final`.
- VoxtMini has its own page on actnow.dev (actnow.dev/voxtmini), linked from Settings → About with its download; updates come from its own feed there.
- **VoxtMini has its own identity on the Mac** (bundle id `dev.hehehai.voxtmini`, folders `~/Library/…/VoxtMini`, links `voxtmini://`), so it no longer shares one with Voxt 2. The first start moves your history, recordings, dictionary, settings and model claims over by itself. macOS asks once more for the microphone and Accessibility: grant them again.

### Fixed

- A dictation into a web page's text box (seen in Arc) sometimes did not go in, and the answer card said "The text did not show up where you type" although the cursor was in the box. VoxtMini now sends its keys as Voxt does, after every app's keyboard hooks, so a busy Mac cannot hold them up; and when the box still shows nothing half a second after ⌘V, with nothing else changed, it sends ⌘V once more before showing the card.
- Clicks anywhere on the Mac could stall for seconds when VoxtMini's helper was swapped out: the helper now only listens to the mouse.
- Permissions no longer flicker when VoxtMini comes to the front.
- Live text no longer stops after the speech model was slow to start.

### 中文

#### 新增

- **远程模型，由你选择**：在模型页设置远程语音识别和语言模型服务（OpenAI、豆包、阿里云百炼、Gemini Live、阶跃星辰、智谱、小米 MiMo；Anthropic、Gemini、DeepSeek、OpenRouter 等；本机的 Ollama、LM Studio、oMLX），再在功能页里选用。只有这个功能把它的音频或文字发出去，而且只发给这个服务；“自动”总是本地模型。密钥保存在钥匙串里，可以与其他 ActNow app 共用。OpenAI 类服务可以用 Responses API，转写可以联网搜索。
- **Apple 语音识别和 Apple 智能**作为本地模型，无需下载（只在本机运行；Apple 智能需要 macOS 26）。
- **统一的模型页**：语音识别和语言模型、本地和远程都在一页，可以筛选，也可以隐藏模型。更多本地模型（标为实验性）：Whisper large-v3-turbo、large-v3 和 small（没有实时文字）、Qwen3-ASR 1.7B 6-bit、Gemma 4、Qwen3.5 9B、Ministral 3、LFM2 等。
- **词典**：分类、每个词条的使用次数、只在某个应用增强分组里生效的词条，历史里标出词典做的更正。
- **历史**：播放一条记录的录音；针对一条记录继续提问，由转写的模型回答并随记录保存。
- **快捷键**：鼠标按键和预设（包括 fn）；转写的答案卡片显示时，按空格继续追问。
- **输出和录音**：结果留在剪贴板（默认开）、Esc 取消录音（开）、显示实时文字（开），以及语音结束指令（关）：说“over”“完毕”或“以上”再停顿一下就停止录音。
- **在程序坞中显示图标**（默认关）；关掉窗口后，无论显示哪个图标，VoxtMini 都继续运行。
- 窗口不在前台时，下载完成或失败会发系统通知；菜单栏里有麦克风子菜单；拖动即可调整麦克风顺序。
- 来自 actnow.dev 的公告，以通知的形式各显示一次。
- **每个功能一份可编辑的提示词**，取代“你的规则”：转录的整理、翻译和转写各自显示提示词，可以随意修改，可以插入变量，也可以恢复默认。输入说明、词典、应用增强的场景和输出格式仍由 VoxtMini 负责（见“查看完整提示词”）。你写过的规则会保留，接在提示词末尾。
- **按模型设置**，在模型页模型的 ⋯ 菜单里：只显示这个模型支持的参数（思考、温度、Top-p、Top-k、Min-p、重复惩罚、最大输出；语音识别模型可提示主要语言）；留空则使用 VoxtMini 调好的值。模型卡片更紧凑。
- 设置 → 诊断与关于 里可以自检网络、磁盘和钥匙串，并测试代理连接；崩溃后下次启动会提示查看报告。

#### 变更

- **语言**：英文、中文和日文。中文结果一律是简体字（模型写出的繁体字会被转换）；日文不做任何改动。去掉了不支持这三种语言的模型。
- 各处文字更短：说明放进 ⓘ；设置窗口更小。
- 只有某个功能用 Apple 语音识别时才请求“语音识别”权限。
- VoxtMini 现在放在 GitHub 上原来 Voxt 的仓库里（hehehai/VoxtMini）；Voxt 的历史到标签 `voxt-final` 为止。
- VoxtMini 在 actnow.dev 上有了自己的页面（actnow.dev/voxtmini），设置 → 诊断与关于 里链接它和下载页；更新也来自那里它自己的更新源。
- **VoxtMini 在 Mac 上有了自己的身份**（bundle id `dev.hehehai.voxtmini`，文件夹 `~/Library/…/VoxtMini`，链接 `voxtmini://`），不再和 Voxt 2 共用。第一次启动时自动搬过历史、录音、词典、设置和模型声明。macOS 会再请求一次麦克风和辅助功能权限：请重新授权。

#### 修复

- 往网页输入框（在 Arc 里遇到）里听写时，有时文字没进去，答案卡片说“文字没有出现在输入位置”，其实光标一直在框里。现在 VoxtMini 像 Voxt 一样，把按键发在所有 App 的键盘钩子之后，Mac 忙时也不会被拖住；⌘V 后半秒输入框还没变化、其他也都没变时，会再发一次 ⌘V，仍不行才显示卡片。
- VoxtMini 的辅助进程被换出内存时，整台 Mac 的点击可能卡住几秒：现在辅助进程对鼠标只监听。
- VoxtMini 回到前台时权限状态不再闪烁。
- 语音识别模型启动慢时，实时文字不会再中断。

## [0.1.0-beta.2] - 2026-10-27

### Added

- History entries have a context menu: right-click (or Control-click) one to copy its result or its recognised text, show its details, show its recording in Finder, or delete it. Home's recent results have the same menu. In History a selected entry also takes ⌘C (copy) and Delete.
- **Keep models loaded** (Local models → Advanced): how long a model stays in memory unused. Automatic, the default, is as before (speech 10 minutes, language models 5); you can choose 5, 15 or 30 minutes, 1 hour, or until VoxtMini quits, so that every dictation starts at once. Other ActNow apps can still ask VoxtMini to free the memory of models it is not using. A change applies at once.
- **Sounds to choose** (Settings → Audio → Play sounds): the start and the stop sound are each chosen from the ActNow family's sound library (from React Bits Sound Lab, in the builds from actnow.dev; Tally and Wrap by default), or macOS's system sounds, or none. A compact picker searches them (names and tags), filters by type, plays each with ▶ (again to stop) and sets their volume in steps; a Try button plays the choice. A Voxt pair chosen in an earlier build is kept as those system sounds. A build from source without the library plays Pop and Tink.
- **Mute system audio while recording** (Settings → Audio, on by default): the current output device is muted from just after the start sound until the recording stops, so that videos, music or calls are not recorded; a device you muted stays muted, one you unmute during the recording stays on, and a device that cannot be muted leaves the recording as it is (the overlay says so). No permission is needed. If VoxtMini or its helper stops while muting, the sound comes back at once, or at the next start.
- **A notice when your Mac is short of memory**: when the language model was slow, or did not answer in time, while the Mac's swap was over 90% full, the overlay says "Low memory slows the model: quit unused apps." after the text went in. It shows at most once each time VoxtMini runs.
- **History settings** (the button beside History's search field): keep the recordings (the same switch as Settings → Privacy), choose the folder they are kept in (the recordings already kept move there, each one copied and checked before the original is deleted; if the folder is on a drive that is not connected, new recordings go to the default folder until it is back), see how much room they take, export them (all, or those of the tab shown) into a folder you choose, named by their date and first words, or delete them all and keep the texts. **Automatic clean-up**, on as in Voxt: entries older than 3 months are deleted with their recordings; you can choose 1 week to 1 year, keep at most 50 to 1000 entries of each feature, or turn it off. A new setting that would delete entries now asks first, with their number.
- **Retry** a history entry from its recording: a failed entry (or one with no text) shows Retry on its row instead of Failed, in its details and in its context menu; other entries with a recording have Transcribe again. The entry is updated in place (text, status, time); nothing is pasted. The overlay's notice of a failed recognition opens the entry and retries it.
- **Long dictations are recognised while you speak**: after a minute, finished stretches are recognised in the background, cut at pauses, so Stop leaves only the last half-minute or so (on a busy Mac, 104 s of speech: 26 s → 2.4 s after Stop).
- **The overlay says what a recording is waiting for.** When the microphone is slow to start (the first dictation after VoxtMini starts on a Mac short of memory), the microphone icon pulses inside a ring and the overlay says "Starting the microphone…": what you say before the bars light up is not recorded. While the speech model is still loading (the first dictation, or after it was unloaded), only the icon pulses and the bars keep showing your voice: the recording works, and the live text comes once the model is ready.

### Changed

- VoxtMini now has a standalone public repository with its pinned Omni MLX runtime source included. Existing VoxtNew installs keep their app identity, ActNow registration, and update feed.
- **Models are kept in ~/Library/Application Support/ActNow/models**, shared with the other ActNow apps, instead of the Hugging Face cache (~/.cache/huggingface), which cleaning tools treat as a cache. Models already there are brought over at the first start without downloading them again (hard links: the cache stays as it is). Time Machine leaves models out; Settings → Storage → "Back up models with Time Machine" turns it on for all ActNow apps.
- The note of which output device VoxtMini muted is kept in Application Support instead of ~/Library/Caches, so that a cache cleaner run after a crash cannot leave your speakers muted.
- With a dictionary of more than 30 terms, clean-up, translation and rewriting answer sooner: the first words come 1.4–1.9 s sooner on the balanced language model and 0.7 s on the fast one. The terms that a dictation mentions now go with the dictation instead of changing the model's instructions each time.
- The fast speech model gets the 30 most recently changed terms of your dictionary. A longer list made it slower and less accurate; the accurate model still gets up to 500.
- **The result goes where you are typing when it is ready.** If you switch to another app during or after the recording and click into a text field there, the text is inserted there; the app you started in is not brought back. Nothing is typed into a password field or into VoxtMini's own windows, and when no text field is focused (Finder's desktop, a web page you are reading), the result waits in the answer card with Insert and Copy, which now also inserts into the app in front. A selection is still replaced only in the app it was selected in, and app enhancement's auto key (Return…) is pressed only there. The history shows the app the text went into.

### Fixed

- A result that was pasted but did not show up (in a web page in Arc) is no longer lost without a word. VoxtMini now checks that the focused text field changed after the paste. When it did not, the result waits in the answer card and stays on the clipboard (press ⌘V), the auto key is not pressed, and the card says so; when another app had secure input on (a password field, a terminal's Secure Keyboard Entry), the card says that. Where the field cannot tell (some web editors), the text is pasted as before. Your clipboard now comes back as soon as the text shows, instead of half a second later.
- A long dictation no longer fails after 30 seconds of recognition and loses everything (a 4m51s dictation on a Mac short of memory). Recognition now gets 60 s plus 1 s per second of recording; a model that stops answering is still caught after 15 s. If full recognition fails anyway, the live text is used (cleaned up and inserted as usual) and the overlay says so.
- The speech model uses much less memory on long recordings: under 4 GB for a 5-minute dictation (Accurate model) instead of up to 10 GB, which pushed your other apps into swap and slowed the Mac. Recognising a recording again is faster, too.
- When recognition fails or finds no text, the entry keeps the recording for 7 days even when Keep the recordings is off, so that you can retry it; a successful retry deletes it.
- Dictionary terms no longer appear at the end of a dictation where you did not say them ("… 嗯。Voxt, Omni, SGLang."). The speech model wrote out the dictionary it was given when part of a recording had no speech, such as the pause before Stop at the end of a long dictation. Such an ending is now checked against the same audio recognised without the dictionary, and terms you did not say are removed; terms you did say stay, also at the end of a sentence.

### 中文

#### 新增

- 历史记录有了右键菜单：右键（或按住 Control 点）一条记录，可以复制结果或识别原文、查看详情、在访达中显示录音，或者删除它。首页的最近结果也有同样的菜单。在历史页选中一条记录后，也可以按 ⌘C 复制、按 Delete 删除。
- **保持模型载入**（本地模型 → 高级）：模型闲置多久后从内存卸载。默认“自动”与以前相同（语音识别 10 分钟、语言模型 5 分钟）；也可以选 5、15、30 分钟、1 小时或“直到退出 VoxtMini”，让每次口述都立即开始。其他 ActNow app 仍然可以请 VoxtMini 释放闲置模型占用的内存。修改立即生效。
- **可选的提示音**（设置 → 音频 → 播放提示音）：开始和结束提示音分别从 ActNow 家族提示音库里选（来自 React Bits Sound Lab，只在 actnow.dev 的官方构建里；默认“开录”和“收工”），也可以选 macOS 系统声音或无声。选择器很紧凑：可以搜索（名字和标签）、按类型筛选、用 ▶ 逐个试听（再点一下停止）、按档位调音量；试听按钮播放当前选择。以前版本选的 Voxt 预设保留为对应的系统声音。没有提示音库的源码构建播放 Pop 和 Tink。
- **录音时静音系统声音**（设置 → 音频，默认开启）：从开始提示音之后到停止录音为止，当前输出设备静音，免得视频、音乐、通话的声音被录进去；你自己静音的设备保持静音，录音中你取消静音后不会再被静音，不支持软件静音的设备照常录音（浮窗会提示）。不需要任何权限。VoxtMini 或辅助进程在静音期间意外退出时，声音会立即恢复，最迟在下次启动时恢复。
- **内存不足时的提示**：Mac 的 swap 用了九成以上、语言模型因此变慢或没有及时响应时，文字插入之后浮窗提示“内存不足，模型变慢：可退出不用的应用。”。每次运行 VoxtMini 最多提示一次。
- **历史设置**（历史页搜索框右边的按钮）：保存录音（和 设置 → 隐私 是同一个开关）；选择录音存放的文件夹（已有录音会一起移过去，每段先复制并校验再删原文件；文件夹在没接上的外接盘上时，新录音先存到默认文件夹，等它回来）；查看录音占用的空间；把录音（全部，或当前 tab 的）导出到你选的文件夹，以日期和开头几个词命名；或者全部删除、保留文字。**自动清理**，和 Voxt 一样默认开启：超过 3 个月的记录连同录音一起删除；可以选 1 周到 1 年，或每种功能最多保留 50 到 1000 条，也可以关掉。新设置会立即删掉已有记录时，先告诉你会删几条并请你确认。
- **重试**：用历史记录保存的录音再识别一次。失败或没有文字的记录，行上的“失败”换成“重试”，详情和右键菜单里也有；其他有录音的记录是“重新识别”。结果原地更新这条记录（文字、状态、用时），不会粘贴。浮窗里识别失败的提示，点一下打开这条记录并重试。
- **长口述边说边识别**：说到 1 分钟以后，已经说完的部分在停顿处切开、在后台识别，停止后只剩最后半分钟左右（Mac 内存紧张时，104 秒口述停止后的等待 26 秒 → 2.4 秒）。
- **浮窗说明录音在等什么。** 麦克风启动慢时（Mac 内存紧张时 VoxtMini 启动后的第一次口述），麦克风图标在一个圆环里闪动，浮窗显示“正在启动麦克风…”：波形亮起之前说的话不会被录下。语音识别模型还在加载时（第一次口述，或者模型被卸载之后），只有图标在动，波形照常跟着你的声音：录音不受影响，模型就绪后实时文字随即出现。

#### 变更

- VoxtMini 现在有独立的公开仓库，并附带固定版本的 Omni MLX 运行时源码。已安装的 VoxtNew 保留原有 app 身份、ActNow 注册和更新源。
- **模型放在 ~/Library/Application Support/ActNow/models**，与其他 ActNow app 共用，不再放在会被清理工具当成缓存的 Hugging Face 缓存（~/.cache/huggingface）里。那里已有的模型在首次启动时直接拿过来（硬链接，原缓存不动），不用重新下载。Time Machine 默认不备份模型，可在 设置 → 存储 →“用 Time Machine 备份模型”中为所有 ActNow app 打开。
- VoxtMini 静音了哪个输出设备的记录改放在 Application Support，不再放在 ~/Library/Caches，崩溃后即使清理了缓存，扬声器也不会一直静音。
- 词典超过 30 条时，整理、翻译和转写更快开始输出：均衡语言模型快 1.4–1.9 秒，快速模型约快 0.7 秒。口述里提到的词条现在随口述一起发给模型，不再每次改动模型的指令。
- 快速语音识别模型只使用词典里最近修改的 30 条。更长的列表会让它更慢、更不准；精准模型仍可使用最多 500 条。
- **结果插入到它出来时你正在输入的地方。** 录音中或录完后切到另一个 App、点进那里的输入框，文字就插到那里，不会再切回开始录音的 App。密码框和 VoxtMini 自己的窗口里不会输入任何东西；没有选中输入框时（访达的桌面、正在看的网页），结果留在答案卡片里，可以插入或复制，卡片的“插入”现在也插进当时在前台的 App。替换选区仍然只在选中文字的那个 App 里进行，应用增强的自动按键（Return 等）也只在那里按。历史记录仍记在开始录音的 App 下，详情里另外写明文字插入到了哪个 App（“已插入到 X”）。

#### 修复

- 粘贴了却没有出现的结果（Arc 里的网页）不会再悄无声息地丢掉。VoxtMini 现在会确认粘贴后焦点所在的输入框确实变了。没有变时，结果留在答案卡片里，并且留在剪贴板上（按 ⌘V 即可粘贴），不按自动按键，卡片里写明原因；另一个 app 开启了安全输入（密码框、终端的“安全键盘输入”）时，卡片会说明这一点。输入框无法告知内容的地方（部分网页编辑器）照常粘贴。原来的剪贴板在文字出现后立即恢复，不再固定等半秒。
- 长口述不会再因为识别超过 30 秒而失败、什么都没留下（内存紧张的 Mac 上一段 4 分 51 秒的口述）。识别时限改为 60 秒加录音每秒 1 秒；模型停止响应仍在 15 秒内发现。完整识别仍然失败时，使用实时识别的文字（照常整理、插入），浮窗会说明。
- 长录音时语音识别模型占用的内存大大减少：5 分钟的口述（精准模型）不到 4 GB，以前最多 10 GB，会把其他应用挤进 swap、拖慢 Mac。重新识别一段录音也更快了。
- 识别失败或没有识别出文字时，即使“保存录音”关着，这条记录也保留录音 7 天，方便重试；重试成功后删除。
- 词典里的词不会再出现在你没说过它们的口述末尾（“……嗯。Voxt，Omni，SGLang。”）。录音中没有说话的部分（比如长口述结束前、按停止之前的停顿）会让语音模型把给它的词典原样写出来。现在这样的结尾会和不带词典识别的同一段音频核对，删掉你没说过的词条；说过的词条照常保留，在句末也一样。

## [0.1.0-beta.1] - 2026-10-17

### Added

- The first version of VoxtMini: voice input for macOS on local models only. Press a shortcut in any app, speak, and the text appears where your cursor is. Audio and text never leave your Mac.
- Local speech recognition: two models, accurate (recommended) and fast, with the text shown live as you speak, and a voice detector that sends only speech to them.
- Local language models: a balanced one (recommended), a fast one and a translation model, for clean-up, translation and rewriting.
- Transcribe, with an optional clean-up of fillers, false starts and punctuation; Translate, the selected text or what you say; Rewrite, the selected text or new text from a spoken request, with follow-ups in the answer card.
- App enhancement: groups of apps and websites with their own scene prompt and a key pressed after inserting.
- Dictionary: its terms help the speech model hear your names and jargon, and the language model write them as you spell them.
- The Local models page: download, pause and resume, every file verified, delete; the memory a loaded model uses. Downloads use the system's proxy, or a mirror when Hugging Face cannot be reached.
- A setup guide that installs the two recommended models and tries each feature; history, the overlay, the menu bar, shortcuts and settings.
- Shortcuts: tap the right Option key to transcribe, right Option with Shift to translate, Control with right Option to rewrite; Control-Option-V pastes the last result. They leave fn to Auralink, so the two apps run side by side.
- Updates from actnow.dev, with a Beta channel (Settings → About). The app is signed and notarised.

### 中文

#### 新增

- VoxtMini 的第一个版本：只用本地模型的 macOS 语音输入。在任意 App 里按下快捷键说话，文字出现在光标处。音频和文字不会离开你的 Mac。
- 本地语音识别：精准（推荐）和快速两个模型，说话时实时显示文字；声音检测只把说话的部分交给它们。
- 本地语言模型：均衡（推荐）、快速和翻译专用三个模型，用于整理、翻译和改写。
- 转录，可以整理掉口头语、说了一半的话并补上标点；翻译，选中的文字或说的话；转写，改写选中的文字或按语音要求写新内容，并可在答案卡片里继续追问。
- 应用增强：把 App 和网站分组，每组有自己的场景提示词和插入后的按键。
- 词典：词条帮助语音识别模型听准你的人名和术语，并让语言模型照你的写法输出。
- 本地模型页：下载、暂停和继续下载，每个文件都经过校验，可删除；显示已加载模型占用的内存。下载走系统代理，连不上 Hugging Face 时改用镜像。
- 设置引导：安装推荐的两个模型，并把每个功能试一遍；还有历史、浮窗、菜单栏、快捷键和设置。
- 快捷键：单按右 Option 转录，右 Option 加 Shift 翻译，Control 加右 Option 转写；Control-Option-V 粘贴上一条结果。fn 留给 Auralink，两个 app 可以同时使用。
- 从 actnow.dev 更新，有 Beta 通道（设置 → 诊断与关于）。app 已签名并经过公证。
