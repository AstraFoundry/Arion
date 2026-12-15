## 0.1.9

### English

For macOS 14 or later on Apple silicon and Windows x64.

- Open Settings › Memory to choose which dictations, selections, clipboard entries, agent conversations or screen captures to save. Memory and all sources start off. Arion redacts records and encrypts them on this device.
- Connect PowerContext or Nowledge Mem to receive records from allowed sources. When a gateway is unavailable, Arion keeps pending deliveries locally. The optional read-only MCP server lets local agents search saved records and recall from connected gateways.
- Sign in to DeepSeek Platform under Accounts & subscriptions or keep using your API key. Cloud polishing requires explicit selection and may use your account balance.
- Download the local polishing model as a backup. If the cloud connection fails, Arion can retry locally within the remaining time.

macOS releases use Developer ID signing and Apple notarization. The Windows installer has no publisher signature. Model weights download separately. See RELEASE-STATUS.md for validation limits and SHA256SUMS for checksums.

### 中文

适用于运行 macOS 14 或更高版本的 Apple 芯片 Mac 和 Windows x64。

- 在「设置 › 记忆」中选择要保存的听写、选中文本、剪贴板记录、智能体对话或屏幕识别文字。记忆门户和各项来源默认关闭。Arion 会对记录脱敏并在本机加密保存。
- 连接 PowerContext 或 Nowledge Mem 后，Arion 会把你为各网关选定的来源记录发送给对应网关。网关不可用时，待投递内容保留在本机。开启只读 MCP 服务后，本地智能体可以搜索本机记录，也可以向已连接的网关召回记忆。
- 可登录 DeepSeek 开放平台账号，也可以继续使用 API 密钥。云端润色需要主动选择，使用时可能会扣除账号余额。
- 可提前下载本地润色模型作为备用。云端连接失败时，Arion 可以在剩余时间内尝试本地润色。

macOS 安装包使用 Developer ID 签名并通过 Apple 公证。Windows 安装程序暂时没有发布者签名。模型权重单独下载。验收范围见 RELEASE-STATUS.md，校验值见 SHA256SUMS。

## 0.1.7

### English

Update for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Turn off Show what you say in Settings › General to keep recognized text out of the pill. The switch stays on until you turn it off. While listening, the pill shows how many words were recognized. After you release, it shows Transcribing… until the outcome. What gets inserted is unchanged.
- After an update, Settings shows what's new since you last finished or skipped it. Each highlight is a short recording and a few lines, newest first. Skip, Done or Escape remembers this version. About › See what's new opens the newest highlights again. A new install does not show them.
- On macOS, a login-item start stays in the menu bar. The launch event is read when the app has finished launching, so Settings does not open on its own.
- On Windows, uninstall still removes the shortcut, the uninstall entry and the installed files when clearing notifications fails. Installing still stops if notification registration fails.
- On-device recognition can reuse the previous reading of the current segment. The recognizer keeps only text it would have produced itself, and a reading does not carry into the next segment or session.
- When polishing fails, the local diagnostic log records which step closed and a reason category. The log still omits the text, the prompt and provider details.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的更新版本。

- 在「设置 › 通用」中关闭「显示说的话」，药丸不再显示识别出的文字。这个开关默认开启。听写时，药丸显示已识别的字数。松开后显示「正在转写…」，直到出结果。写入的内容不变。
- 更新后，设置会显示自上次看完或跳过以来的新功能。每条是一段短录屏和几行说明，最新的在前。跳过、完成或 Esc 会记住这个版本。「关于 › 查看新功能」会再次打开最新的说明。新安装不会显示。
- 在 macOS 上，登录时启动仍留在菜单栏。启动事件在应用完成启动时读取，因此设置窗口不会自行打开。
- 在 Windows 上，清除通知失败时，卸载仍会移除快捷方式、卸载项和已安装的文件。安装时若通知注册失败，仍会中止。
- 本机识别可以把当前这一段的上一次转写交给识别进程作参考。识别器只保留它自己也会写出的文字，这段参考不会进入下一段或下一次听写。
- 润色失败时，本地诊断日志会记下结束的步骤和原因类别，不记录原文、提示词或服务商信息。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.6

### English

Update for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Select text and choose a prompt for Claude or ChatGPT, copy it, or add it to vocabulary. Selection actions stay off until you turn them on, and the bar can be turned off for an hour, a site, an app, or altogether.
- Until the first dictation, Overview shows the key to hold. Settings, the menu bar panel and setup use flat cards.
- Show a thumbnail for a copied PNG, JPEG, GIF, WebP or BMP file in clipboard history.
- On Windows, wait for a slow app to read a pasted dictation, and leave the text on the clipboard when it does not arrive.
- On macOS, paste after copying from WeChat when the clipboard includes types macOS cannot read.
- Keep dictation available when a saved update no longer matches the installed app.
- Show a menu bar state only when Arion is not ready.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的更新版本。

- 选中文字后，可交给 Claude 或 ChatGPT、复制，或加入词库。划词操作默认关闭，也可按一小时、网站、应用或完全关闭工具条。
- 第一次听写之前，概览页显示要按住的按键。设置、菜单栏面板和初始设置使用扁平卡片。
- 剪贴板历史为复制的 PNG、JPEG、GIF、WebP 或 BMP 文件显示缩略图。
- Windows 会等待反应较慢的应用读取粘贴的听写内容；若没有写入，则把文字留在剪贴板上。
- 在 macOS 上，从微信复制后仍可粘贴，即使剪贴板包含 macOS 无法读取的类型。
- 已保存的更新与当前安装不一致时，听写仍然可用。
- 菜单栏只在 Arion 未就绪时显示状态。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.5

### English

Update for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add an optional second dictation shortcut in Settings › Dictation.
- Start capturing speech earlier during dictation setup and keep the end of a long transcript visible in the dictation overlay.
- Explain why cloud polishing fell back to the original transcript and add an opt-in reasoning setting for models that support it.
- Choose the highlighted candidate's text color or let Arion recommend a color based on contrast.
- Keep copied files out of clipboard history until file history is enabled.
- On Windows, send a clean Ctrl+V when delivering text through the clipboard and label the result as pasted.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的更新版本。

- 在「设置 › 听写」中可添加第二个听写快捷键。
- 在听写初始化时更早开始采集语音，并在听写浮窗中持续显示长转写的末尾。
- 云端润色回退到原始转写时会说明原因，并为支持推理的模型提供可选的推理开关。
- 可自选高亮候选的文字颜色，也可采用 Arion 根据对比度推荐的颜色。
- 开启文件历史记录后，复制的文件才会进入剪贴板历史。
- Windows 通过剪贴板交付文本时会发送独立的 Ctrl+V，并将结果标记为「已粘贴」。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.4

### English

Update for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Open Report a problem from the desktop panel, Settings › About, or the input-method menu. Copy the prompt into your coding agent for help diagnosing the problem and preparing a GitHub issue, or open the issue form directly.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的更新版本。

- 从桌面面板、设置 › 关于或输入法菜单打开「反馈问题」。将提示词复制到常用的编程代理，协助排查问题并准备 GitHub Issue，也可以直接打开问题提交表单。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.3

### English

Update for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add OpenAI-compatible and Anthropic-compatible cloud providers. Enter a Base URL and an API key, then choose a model from that provider's list. The official OpenAI and Anthropic entries stay unchanged. A proxy that does not publish a model list still cannot connect.
- Fix DeepSeek connections that fail while loading the model list.
- On macOS, reuse a stopped capture device between dictation sessions instead of creating a new device each time.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的更新版本。

- 新增兼容 OpenAI 与兼容 Anthropic 的云端服务商。填写 Base URL 和 API 密钥后，从该服务商的模型列表中选择模型。官方 OpenAI 与 Anthropic 条目保持不变。不提供模型列表的代理仍无法连接。
- 修复 DeepSeek 在加载模型列表时无法连接的问题。
- 在 macOS 上，听写会话之间复用已停止的采集设备，不再每次重新创建。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.2

### English

Bugfix release for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Fix recognition inserting the session hotword list into a draft during quiet recordings or pauses at the end of speech. Audio windows below the speech threshold are no longer decoded.
- If recognition copies two or more consecutive hotwords at the start or end of a transcript, decode the same audio once without hotword prompting and use that result. A single matching hotword remains valid; cancellation and worker errors still stop the request.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的问题修复版本。

- 修复安静录音或句尾停顿时，识别将本次会话的热词列表误写入草稿的问题。低于语音阈值的音频窗口不再送入识别。
- 如果识别结果在开头或结尾按顺序复述了两个及以上连续热词，则对同一段音频去掉热词提示重新识别一次，并采用重识别结果。正常识别到的单个热词仍然保留；取消操作或识别进程报错仍会终止请求。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.1

### English

First stable release for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Hold a key to dictate in Chinese, English, or a mix of both. Recognition stays on this computer after the model download, and the sentence is typed at the cursor when you release.
- Optional local polishing, and voice translation on its own shortcut. A cloud model is used only after you choose a provider and a model.
- Offline Pinyin keyboard with local candidate ranking and vocabulary. Corrections you make are learned in supported macOS editors.
- Opt-in encrypted clipboard history, opened with its shortcut.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable. Model weights download separately. Multi-device sync, Windows edit-learning, clean-machine acceptance, production old-to-new update acceptance, and real-service cloud and translation acceptance remain open. This tag stages the release and opens a GitHub draft; it does not publish the stable update channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的第一个正式版本。

- 按住快捷键即可听写中文、英文或中英混合句。模型下载后识别在本机进行，松开按键时写入光标处。
- 可选的本地润色，以及独立的语音翻译快捷键。只有在你选择服务商和模型后才会使用云端模型。
- 离线拼音键盘，带本地候选排序和词库。在受支持的 macOS 编辑器里，你的修改会被记住。
- 可选的加密剪贴板历史，通过快捷键打开。

macOS 发布包要求 Developer ID 签名和 Apple 公证。Windows 仍无发布者签名。模型权重单独下载。多设备同步、Windows 纠错学习、全新机器验收、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。此标签会暂存发布并创建 GitHub 草稿，不会发布稳定更新渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

### Thanks

- [stvlynn](https://github.com/stvlynn)
- [zacharyhaha](https://github.com/zacharyhaha)
- [AllenWriter](https://github.com/AllenWriter)
- [gavi102803](https://github.com/gavi102803)
- [liangchen-harold](https://github.com/liangchen-harold)

### Issues

- [alterxyz](https://github.com/alterxyz)
- [HereOrCode](https://github.com/HereOrCode)
- [hagemon](https://github.com/hagemon)
- [jackeyzzz12138](https://github.com/jackeyzzz12138)

### 提交

- [stvlynn](https://github.com/stvlynn)
- [zacharyhaha](https://github.com/zacharyhaha)
- [AllenWriter](https://github.com/AllenWriter)
- [gavi102803](https://github.com/gavi102803)
- [liangchen-harold](https://github.com/liangchen-harold)

### Issue

- [alterxyz](https://github.com/alterxyz)
- [HereOrCode](https://github.com/HereOrCode)
- [hagemon](https://github.com/hagemon)
- [jackeyzzz12138](https://github.com/jackeyzzz12138)

## 0.1.0-alpha.23

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Show terms acceptance and optional usage sharing beside sign-in during onboarding. Terms starts accepted; usage sharing stays off until chosen. Each document link stays on the same line as its checkbox.
- Default new keyboard profiles to six candidates per page. Saved page sizes stay unchanged.
- Let the clipboard picker paste into the captured window when accessibility focus is missing but that window is known. Pointer and caret geometry only place the picker.
- Keep read-only file access for clipboard history on this device across restart and dictation, and leave those grants off the system clipboard and drag offers.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 在首次引导的登录旁显示条款接受和可选的用量共享。条款默认接受，用量共享在勾选前保持关闭。每个文档链接与对应复选框保持在同一行。
- 新的输入法配置默认每页显示六个候选。已保存的页大小保持不变。
- 剪贴板选择器在辅助功能没有焦点、但仍能确认原窗口时，可以粘贴回该窗口。指针和光标位置只用于摆放选择器。
- 剪贴板历史的只读文件访问权限留在本机，重启和听写后仍然有效，且不会进入系统剪贴板或拖放。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.22

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Remove the clipboard-history entry from the menu panel; open the picker with its shortcut.
- Add two-stage local keyboard ranking and contextual whole-input candidates, with bundled scoring resources and inference resuming after dictation.
- Let the Chinese/English switch use Shift or Caps Lock, learn English words confirmed by switching, and require full spelling for unfamiliar uncommon English words.
- Use reference context in final polishing and consistently apply the option to omit sentence-final punctuation.
- Bring account continuation, polishing and translation into onboarding, and wait for the platform's usage-sharing answer before reporting usage.
- Improve vocabulary editing, Windows typography and the tray panel; disable clipboard-history entry points when its master switch is off.
- Improve delivery to the frontmost app, retry temporary Windows clipboard contention, and serialize microphone startup and cleanup.
- Tighten relay, sign-in callback and update-file bounds, and reuse native build outputs in CI.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 移除菜单面板中的剪贴板历史入口，通过快捷键打开选择器。
- 新增两阶段本地输入法排序和结合上下文的整段候选，随包提供评分资源，并在听写结束后恢复输入法推理。
- 支持使用 Shift 或 Caps Lock 切换中英文，学习切换时确认的英文词；不熟悉的低频英文词需完整拼写才进入候选。
- 最终润色使用参考上下文，并统一执行省略句末标点的设置。
- 在首次引导中加入账户登录、润色和翻译设置；等待平台返回用量共享选择后再上报用量。
- 改进词库编辑、Windows 字体与托盘面板；关闭剪贴板历史总开关时同步关闭相关入口。
- 改进向前台应用交付文本的行为，重试 Windows 剪贴板的短暂占用，并串行处理麦克风启动和清理。
- 加强中继请求、登录回调和更新文件的边界检查，并在 CI 中复用原生构建产物。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.21

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Simplify Vocabulary into one entry per correct spelling, with inline incorrect forms and editable Pinyin readings while the Arion input method is installed. New terms appear first.
- Remove the hosted-sync waitlist card from Account settings.
- Keep clipboard history within count and storage limits without expiring entries by age.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 简化词库：每个正确词条统一管理错误形式；安装 Arion 输入法后，可直接编辑拼音读音。新词条优先显示。
- 移除账户设置中的托管同步候补卡片。
- 剪贴板历史按数量和存储容量限制清理，不再按保留天数过期。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.20

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add opt-in local clipboard history. The encrypted store keeps text, file references and images. A compact picker supports search, pins and hover previews. The menu bar no longer shows the last dictation.
- Leave the processed dictation or translation on the clipboard when a global shortcut finds no editable field.
- Report committed daily usage only while signed in with explicit consent, and show whether reporting is on in Settings › Account. Audio and dictated text stay on this device.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 新增可选的本地剪贴板历史。加密存储保留文本、文件引用和图片，紧凑选择器支持搜索、置顶和悬停预览。菜单栏不再显示上一次听写。
- 全局快捷键找不到可编辑输入框时，将处理后的听写或翻译结果留在剪贴板。
- 仅在已登录且明确同意时上报已提交的每日用量，并在设置 › 账户中显示是否正在上报。音频和听写文本仍留在本机。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.19

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add configurable dictation and translation shortcuts with a shared native recorder and conflict feedback.
- Add correct-only recognition hotwords and synchronize eligible learned corrections with the local speech recognizer and keyboard vocabulary.
- Offer offline English words and prefix completion in Chinese input mode, with spelling and frequency admission, personal vocabulary and preserved candidate identity.
- Add opt-in asynchronous local neural candidate ranking; keep native context ranking enabled and group Emoji under Candidates.
- Insert dictation at the live caret and commit pending raw input before standalone Shift switches to English.
- Improve Windows elevated typing, candidate rendering and bundled speech-text fonts; initialize UI Automation before its traversal budget.
- Keep transient paste transactions out of clipboard history, tighten secure capture handling, and update bundled security dependencies.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 支持自定义听写及翻译快捷键，提供共用的原生录入控件和冲突提示。
- 新增仅填写正确词的识别热词，将符合条件的已学习纠错同步至本地语音识别和键盘词库。
- 中文输入模式支持离线英文词及前缀补全，结合拼写、词频和个人词库筛选，并保留候选身份。
- 新增可选的异步本地神经候选排序；原生上下文排序保持启用，Emoji 设置归入候选项。
- 听写在当前光标处插入；单独按 Shift 切换英文前提交尚未确认的原始输入。
- 改进 Windows 提权应用中的输入、候选渲染及语音文本字体，在遍历计时前初始化 UI Automation。
- 避免临时粘贴事务进入剪贴板历史，加强安全输入捕获处理，并更新安全依赖。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.18

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add Emoji candidates for eligible full-word Pinyin input on macOS and Windows, with Unicode sequence metadata preserved and Windows font-coverage checks.
- Reorganize Settings into Speech & Polish, following recognition, polishing, formatting and context. Formatting and context controls appear while polishing is enabled.
- Separate cloud provider setup from activation: opening a provider page no longer switches the active provider. New connections start with a supported fast model.
- Keep failed API-key connection messages on the provider that failed.
- Share translation prompt and hold-key setup across onboarding and settings.
- Open Settings when Arion is explicitly launched or reopened after onboarding; login-item starts stay in the menu bar or system tray.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- macOS 和 Windows 新增完整拼音词候选的 Emoji 联想，保留 Unicode 序列元数据，并在 Windows 上检查系统字体覆盖范围。
- 将设置重组为“识别与润色”，依次呈现识别、润色、排版和上下文；启用润色时显示排版和上下文选项。
- 分离云端服务配置与启用操作：打开服务商页面不再切换当前服务，新连接默认选择受支持的快速模型。
- API Key 连接失败提示仅保留在对应服务商页面。
- 引导和设置共用翻译提示词及按住快捷键配置流程。
- 完成引导后，主动启动或重新打开 Arion 时显示设置；登录启动仍驻留菜单栏或系统托盘。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.17

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add voice translation onboarding with target-language and shortcut setup, and offer more mainstream translation target languages.
- Skip voice translation onboarding while polishing is turned off.
- Streamline desktop copy and move setting descriptions into tooltips.
- Collapse spoken self-repairs before polishing and record cleanup-rules-v2 in the model artifact provenance.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

Native window and isolated updater E2E are not rerun for this tag at the user's request because those checks were already completed. Other CI checks, signing, notarization and release asset verification remain enabled.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 新增语音翻译引导，支持设置目标语言和快捷键，并提供更多常用翻译目标语言。
- 关闭润色时跳过语音翻译引导。
- 精简桌面界面文案，将设置说明移至提示气泡。
- 润色前合并说话中途的自我修正，并在模型产物溯源中记录 cleanup-rules-v2。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

按用户要求，本标签不重复运行已完成的原生窗口及独立更新器 E2E；其余 CI 检查、签名、公证和发布产物校验保持启用。

## 0.1.0-alpha.16

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add idle update reminders after dictation, with per-version suppression, Later/Dismiss actions and persistent tray/About entries. System reminders follow OS notification permission. Related: [#12](https://github.com/AstraFoundry/Arion/issues/12).
- Add an opt-in automatic update download setting, separate from automatic checks. Updates download and verify in the background, then wait for a user-requested restart that respects active input and resource work. Related: [#13](https://github.com/AstraFoundry/Arion/issues/13).
- Keep each cloud provider's API key separately when switching providers, and migrate the previously saved active credential. Keys already overwritten by an older version cannot be recovered. Related: [#15](https://github.com/AstraFoundry/Arion/issues/15).
- Add voice translation through the shared local/cloud polishing pipeline, with a dedicated shortcut and English or Simplified Chinese target language. Translation failures retain the recognized original without inserting untranslated text.
- Improve formatter handling of ASR punctuation and false starts, scale its output budget with source length, and apply one explicit thinking-off policy to local and cloud polishing.
- Add account-notice notification transport and local polishing-evaluation tooling; refresh the bundled contributor list.
- Correct native CI fixtures for constrained macOS displays and resolved Windows temporary installation paths, retaining exact window-size and acknowledged-update cleanup checks.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. Native Windows notification delivery, clean-machine acceptance, production old-to-new update acceptance and real-service cloud/translation acceptance remain open. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 新增听写结束后在空闲时展示的更新提醒，支持按版本去重、稍后处理和关闭，并保留菜单栏及“关于”入口；系统提醒遵循操作系统通知权限。关联：[#12](https://github.com/AstraFoundry/Arion/issues/12)。
- 新增默认关闭的自动下载更新设置，与自动检查分开控制。更新在后台下载并校验，等待用户主动请求重启；重启会避开正在进行的输入及资源任务。关联：[#13](https://github.com/AstraFoundry/Arion/issues/13)。
- 切换云端服务商时分别保留各自的 API Key，并迁移旧版当前保存的凭据。旧版已经覆盖丢失的 Key 无法恢复。关联：[#15](https://github.com/AstraFoundry/Arion/issues/15)。
- 新增语音翻译，复用本地或云端润色流程，提供独立快捷键及英语、简体中文目标语言。翻译失败时保留识别原文，不将未翻译内容直接写入目标。
- 改进润色对识别标点和说话中途重述的处理，按原文长度调整输出预算，统一本地和云端润色的关闭思考策略。
- 新增账户消息通知传输及本地润色评估工具，刷新随包贡献者名单。
- 修正原生 CI 测试对 macOS 屏幕可用高度及 Windows 临时安装目录解析路径的假设，保留窗口尺寸和更新收据清理断言。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。Windows 原生通知投递、全新机器、生产版本跨版本更新，以及云端服务和翻译的实际服务验收仍待完成。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

### Related pull requests / 相关合并

- [#17 — Staged updates and system-controlled notifications](https://github.com/AstraFoundry/Arion/pull/17)
- [#16 — Keep an API key for each cloud provider](https://github.com/AstraFoundry/Arion/pull/16)

[Full changelog](https://github.com/AstraFoundry/Arion/compare/v0.1.0-alpha.15...v0.1.0-alpha.16)

## 0.1.0-alpha.15

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Keep expanded candidates open during partial selection and suffix edits; preserve the macOS candidate panel height until collapse or completion.
- Render the onboarding laptop illustration as one CPU-rasterized bitmap to prevent missing keycaps and text during animation.
- Redraw the illustration only when its pose changes, using pixel-aligned parallel rasterization shared across macOS and Windows.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 候选展开后，部分选词和剩余拼音编辑保持展开；macOS 候选窗口保留高度，直到主动收起或本次输入结束。
- 将引导页笔记本插图绘制为单张 CPU 位图，修复动画期间键帽和文字缺失的问题。
- 插图仅在姿态变化时重绘，macOS 和 Windows 共用像素对齐的并行绘制实现。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.14

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Update dictation-key onboarding with an animated native laptop illustration, a key picker and visual key-press feedback.
- Share the illustration and animation implementation across macOS and Windows.
- Include the latest main-branch onboarding changes in versioned release installers and signed update archives.

macOS release packages require Developer ID signing and Apple notarization. Windows publisher signing remains unavailable for this preview. Model weights download separately. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for acceptance limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 更新听写按键引导，加入原生笔记本动画、按键选择和按下反馈。
- macOS 和 Windows 共用插图与动画实现。
- 将最新 main 分支的引导改进纳入新版安装包及带签名的更新归档。

macOS 发布包要求 Developer ID 签名和 Apple 公证；Windows 预览版仍无发布者签名。模型权重单独下载。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验收范围及校验信息见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.13

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Add Windows offline Pinyin and TSF voice input, with shared Rime schemas, candidate ordering and learning logic across macOS and Windows.
- Repair Windows candidate layout refresh after composition changes, input-method registration and model readiness reporting.
- Add a stable Windows input-method loader and versioned cores. Compatible active cores remain usable until safe release; legacy components already loaded in applications may require those applications to fully exit once.
- Enable Windows local GGUF polishing with a bundled CPU runtime and protected worker lifecycle.
- Fix Windows overlay transparency and background worker console windows, and improve the EXE installer and onboarding flow.
- Extend native input-method, package, update and shared-engine regression coverage.

This is an early preview. Windows publisher signing, clean-machine acceptance and broad editor compatibility remain open. Installed owned-editor candidate checks pass; this does not establish seamless upgrades in every already-running application. Model weights download separately. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- 新增 Windows 离线拼音和 TSF 语音输入，两端共用 Rime 方案、候选排序和学习逻辑。
- 修复 Windows 组合输入后的候选框布局刷新、输入法注册和模型就绪状态判断。
- 新增固定的 Windows 输入法加载入口与版本化核心。兼容的活动核心可继续使用直到安全释放；已经加载早期旧组件的应用可能需要完全退出一次。
- 支持 Windows 本地 GGUF 润色，随包提供 CPU 运行时并完善工作进程生命周期。
- 修复 Windows 悬浮窗透明度及后台工作进程的控制台窗口，改进 EXE 安装器和首次使用流程。
- 扩展原生输入法、打包、更新和共享引擎回归测试。

这是早期预览版。Windows 发布者签名、全新机器和广泛编辑器兼容性仍待验收。已安装版本在自有测试编辑器的候选框检查通过，但不代表所有运行中应用均可无感升级。模型权重单独下载；GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。详见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.12

### English

Preview for macOS Apple silicon (macOS 14 or later) and Windows x64.

- Include the Windows installer and cryptographically signed update archive in alpha releases. The Windows application and installer do not have an Authenticode publisher signature; Windows security policies may warn or block execution.
- Protect Windows text delivery against stale sessions, cancellation, changed focus/selection and standard password fields; stop remaining input batches when a session loses ownership.
- Repair Windows UI Automation provider initialization and refuse context reads when field safety cannot be established.
- Give Windows accessibility initialization a separate bounded startup phase while preserving the 1.5-second window traversal limit.
- Fix update rollback leaving newly added files or directories behind when another destination is locked.
- Remove the MSVC OpenMP redistributable dependency from the Windows CPU speech worker and reject unbundled runtime DLLs during packaging.
- Reload the same speech runtime for a new request after cancellation times out and retires its process; cancelled requests are never replayed.
- Add Windows native, installed-application speech, microphone and updater regression coverage. Actual CPU/Vulkan recognition and five installed-product speech scenarios pass on the documented development host.

This is an early preview. Mixed-language technical terms still have recognition errors. Windows TSF and local polishing are unsupported. Clean-machine/editor compatibility and a real production-channel old-to-new upgrade remain open. Model weights download separately. GitHub publication and release-storage staging do not publish the Arion center beta channel. See RELEASE-STATUS.md and SHA256SUMS for limits and verification.

### 中文

适用于 macOS Apple 芯片（macOS 14 或更高版本）和 Windows x64 的预览版本。

- Alpha 发布新增 Windows 安装包及带加密签名的更新归档。Windows 程序和安装包尚无 Authenticode 发布者签名，系统安全策略可能警告或阻止运行。
- 加强 Windows 文本输入保护：拒绝过期会话、取消、焦点或选区变化及标准密码框；会话失去目标所有权时停止后续输入批次。
- 修复 Windows UI Automation 提供程序初始化，并在无法确认字段安全时拒绝读取上下文。
- 为 Windows 辅助功能初始化设置独立、有界的启动阶段，同时保留 1.5 秒的窗口遍历限制。
- 修复更新过程中目标文件被锁定时，回滚遗留新增文件或目录的问题。
- 移除 Windows CPU 语音运行时对 MSVC OpenMP 可再发行库的依赖，并在打包时检查未随包提供的运行库 DLL。
- 修复取消超时回收语音进程后无法继续识别的问题：新请求重新加载同一运行时，已取消请求不会重放。
- 新增原生交互、安装后语音、麦克风及更新回归测试；CPU/Vulkan 真实识别与五项安装后语音场景已在记录的开发机通过。

这是早期预览版。中英混合技术词仍有识别错误；Windows TSF 和本地润色尚不支持。全新机器、第三方编辑器兼容性及生产渠道旧版本升级仍待验收。模型权重需单独下载。GitHub 发布及存储暂存不会自动发布 Arion 中心的 beta 渠道。验证限制和校验值见 RELEASE-STATUS.md 与 SHA256SUMS。

## 0.1.0-alpha.11

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Update the local polishing cleanup prompt, preserving separate scene and language rules and isolating source text from context.
- Add polishing punctuation choices: smart, full, omit sentence-final punctuation, or spaces instead of punctuation. Apply the selected mode to live previews and final text.
- Validate raw polishing output before punctuation conversion so control markers cannot be hidden. Reject conversions that leave only whitespace and keep rejected output out of the preview cache.

This is an early preview. Clean-machine installation, real-service cloud sign-in/provider requests, minimum OS/RAM and old-to-new updates still need acceptance. Recognition stays local and works offline after model provisioning; model weights are downloaded separately. Desktop encrypted sync enrollment remains pending. This alpha includes only the macOS ARM64 installer.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification. GitHub publication and COS staging do not publish the Arion center beta channel.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 更新本地润色的整理提示词，保留按场景和语言划分的规则，并隔离原文与上下文。
- 新增润色标点选项：智能标点、完整标点、省略句末标点、以空格代替标点；所选模式同时应用于实时预览和最终文本。
- 在标点转换前校验润色原始输出，避免控制标记被转换隐藏；拒绝转换后仅剩空白的结果，并防止被拒绝的输出进入预览缓存。

这是早期预览版。全新机器安装、真实云端登录及服务商请求、最低系统和内存要求、旧版本升级仍待验收。语音识别在本机完成，模型准备完成后可离线使用；模型权重需单独下载。桌面加密同步的设备注册尚未完成。本次 alpha 仅提供 macOS ARM64 安装包。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。GitHub 发布及 COS 暂存不会自动发布 Arion 中心的 beta 渠道。

## 0.1.0-alpha.10

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Add Voice input to the macOS input menu, showing the configured dictation key. It toggles dictation while Arion is connected. Group the menu actions and add Open Arion.
- Add full-width character and English punctuation switches to the Chinese input menu. Ctrl+. switches punctuation; the input method remembers both choices.
- Fix input-source removal so reinstalling does not wait on a stale disabled state. Removal switches away, waits for the host to exit and deletes the bundle without disabling the source.
- Mark Settings sections that need attention with a yellow dot for permissions, the dictation key, recognition models or a pending update.
- Add embedded GitHub contributors and Discord/Feishu community links to Settings > About.

This is an early preview. Clean-machine installation, real-service cloud sign-in/provider requests, minimum OS/RAM and old-to-new updates still need acceptance. Recognition stays local and works offline after model provisioning; model weights are downloaded separately. Desktop encrypted sync enrollment remains pending. This alpha includes only the macOS ARM64 installer.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification. GitHub publication and COS staging do not publish the Arion center beta channel.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- macOS 输入法菜单新增“语音输入”，显示当前听写快捷键；Arion 已连接时可切换听写。菜单按功能分组，并新增“打开 Arion”。
- 中文输入菜单新增全角字符及英文标点开关，Ctrl+. 可切换标点；输入法会记住所选状态。
- 修复卸载输入源后重新安装等待过期禁用状态的问题。卸载时先切换到其他输入源，等待输入法进程退出，再删除安装包，不再禁用输入源。
- 设置侧栏用黄色圆点标记需要处理的权限、听写快捷键、识别模型和待安装更新。
- 设置 > 关于新增内置的 GitHub 贡献者列表，以及 Discord、飞书社区入口。

这是早期预览版。全新机器安装、真实云端登录及服务商请求、最低系统和内存要求、旧版本升级仍待验收。语音识别在本机完成，模型准备完成后可离线使用；模型权重需单独下载。桌面加密同步的设备注册尚未完成。本次 alpha 仅提供 macOS ARM64 安装包。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。GitHub 发布及 COS 暂存不会自动发布 Arion 中心的 beta 渠道。

## 0.1.0-alpha.9

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- The dictation pill starts as wide as the finishing hint and widens with the draft in steps, up to a maximum. It does not narrow during a session, so a shorter revision leaves the width alone. Short replies stay a short pill.
- Settings > Keyboard > Highlight color offers yellow (the default), orange, red, pink, purple, blue, green, graphite, and a custom color. The candidate bar fills the selection with that color and uses white or dark text for contrast.

This is an early preview. Clean-machine installation, real-service cloud sign-in/provider requests, minimum OS/RAM and old-to-new updates still need acceptance. Recognition stays local and works offline after model provisioning; model weights are downloaded separately. Desktop encrypted sync enrollment remains pending. This alpha includes only the macOS ARM64 installer.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification. GitHub publication and COS staging do not publish the Arion center beta channel.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 听写胶囊从完成提示的宽度起步，随草稿按步进加宽，直到上限。同一次听写中不会变窄，较短的修订不会把胶囊收回。短句仍是短胶囊。
- 设置 > 键盘 > 高亮颜色提供黄色（默认）、橙色、红色、粉色、紫色、蓝色、绿色、石墨色，以及自定义颜色。候选栏用所选颜色填充当前候选，并按对比度使用白色或深色文字。

这是早期预览版。全新机器安装、真实云端登录及服务商请求、最低系统和内存要求、旧版本升级仍待验收。语音识别在本机完成，模型准备完成后可离线使用；模型权重需单独下载。桌面加密同步的设备注册尚未完成。本次 alpha 仅提供 macOS ARM64 安装包。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。GitHub 发布及 COS 暂存不会自动发布 Arion 中心的 beta 渠道。

## 0.1.0-alpha.8

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Animate the input method's Chinese/English caret badge when switching modes. The previous label folds away and the selected mode unfolds in its place; Reduce Motion skips the flip.
- Add a scrolling feature tour to the marketing site, with product demonstrations for dictation, polishing, mixed-language input, keyboard learning and offline use.

This is an early preview. Clean-machine installation, real-service cloud sign-in/provider requests, minimum OS/RAM and old-to-new updates still need acceptance. Recognition stays local and works offline after model provisioning; model weights are downloaded separately. Desktop encrypted sync enrollment remains pending. This alpha includes only the macOS ARM64 installer.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification. GitHub publication and COS staging do not publish the Arion center beta channel.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 输入法切换中英文时，光标旁的语言标记加入翻转动画：原标签折叠后展开为所选模式；开启“减弱动态效果”时跳过翻转。
- 官网新增随滚动切换的功能导览，展示听写、润色、中英混输、键盘学习和离线使用。

这是早期预览版。全新机器安装、真实云端登录及服务商请求、最低系统和内存要求、旧版本升级仍待验收。语音识别在本机完成，模型准备完成后可离线使用；模型权重需单独下载。桌面加密同步的设备注册尚未完成。本次 alpha 仅提供 macOS ARM64 安装包。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。GitHub 发布及 COS 暂存不会自动发布 Arion 中心的 beta 渠道。

## 0.1.0-alpha.7

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Add optional cloud polishing through ChatGPT sign-in or an API key for OpenAI, Anthropic, Google Gemini, DeepSeek or OpenRouter. Local polishing remains the default. Cloud requests require an explicit engine choice, a connected provider and a selected model; they send final text, its scene and recalled vocabulary only. Audio, cursor/window context and dictation history stay on the device. Credentials use the OS credential store.
- Add guided cloud-provider and model setup in onboarding and Settings. Keep model settings on one section, open recognition and cloud models on their own pages, and show explanations in tooltips. Give update controls their own row.
- Refine the dictation mark: its bars fold into waiting dots, which orbit while polishing runs.
- Retire Intel macOS support for future releases. Supported development targets are macOS Apple silicon and Windows x64; this alpha includes only the macOS ARM64 installer.

This is an early preview. Real-service cloud sign-in/provider requests, clean-machine installation, minimum OS/RAM and old-to-new updates still need acceptance. Cloud polishing has no benchmarked quality or latency claim. Recognition stays local and works offline after model provisioning; model weights are downloaded separately. Desktop encrypted sync enrollment remains pending.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification. GitHub publication and COS staging do not publish the Arion center beta channel.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 新增可选的云端润色：可登录 ChatGPT，或使用 OpenAI、Anthropic、Google Gemini、DeepSeek、OpenRouter 的 API 密钥。本机润色仍为默认选项。只有主动选择云端、连接服务商并选定模型后才会发送请求；仅发送最终文本、场景和召回的词汇。音频、光标周边及窗口上下文、听写历史均保留在本机，凭据存入系统凭据库。
- 在引导和设置中加入分步的云端服务商及模型配置。模型设置保留在同一分区，识别模型和云端模型分别进入详情页，说明使用提示框呈现；更新控制独占一行。
- 改进听写标记：竖条折叠为等待圆点，润色期间圆点环绕运动。
- 后续版本不再支持 Intel Mac。开发支持范围为 macOS Apple 芯片与 Windows x64；本次 alpha 仅提供 macOS ARM64 安装包。

这是早期预览版。真实云端登录及服务商请求、全新机器安装、最低系统与内存要求、旧版本升级仍待验收，尚无云端润色质量或延迟的基准结论。语音识别仍在本机完成，模型准备完成后可离线使用；模型权重需单独下载。桌面加密同步的设备注册尚未完成。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。GitHub 发布及 COS 暂存不会自动发布 Arion 中心的 beta 渠道。

## 0.1.0-alpha.6

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Fix standalone Shift language switching when an editor delivers duplicate modifier events. Preserve the short-tap deadline and chord cancellation; the fix uses shared IMK handling and was accepted locally in Codex and Cursor.
- Validate Input Monitoring consent and actual listener readiness for Right Option dictation. Recover after consent changes, retire native listener threads safely, and reject stale queued key events. See the keyboard shortcut incident report linked from RELEASE-STATUS.md for stale macOS permission-entry recovery.
- Improve input-source setup and activation, and include native Qwen3-ASR workers with accessibility context plus rewriting improvements that preserve recognized names.
- Move update checks and download discovery to the Arion center. Prereleases require Allow beta updates and publication to the center beta channel; GitHub publication alone does not offer this version through the center updater.

This is an early preview. Clean-machine installation, microphone/editor compatibility, minimum OS/RAM and old-to-new update acceptance remain open. Local acceptance on the development Mac does not establish every editor. Desktop encrypted sync enrollment is pending. Model weights are downloaded separately; inference runs locally after provisioning. No Intel or Windows installers are included.

See RELEASE-STATUS.md for evidence and limitations, and SHA256SUMS for file verification.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 修复编辑器重复发送修饰键事件时，轻按 Shift 无法切换中英文的问题。保留轻按时限和组合键取消规则；修复作用于通用 IMK 路径，已在本机 Codex、Cursor 中验收。
- 右 Option 录音快捷键会检查输入监控权限及监听器实际状态；支持权限变更后恢复、安全结束原生监听线程，并丢弃旧监听器排队的按键事件。macOS 旧权限条目的恢复方式见 RELEASE-STATUS.md 链接的故障报告。
- 改进输入法安装和激活，包含原生 Qwen3-ASR 语音引擎、辅助功能上下文，以及保留已识别名称的润色改进。
- 更新检查与下载发现迁移到 Arion 中心。测试版需开启“允许测试版更新”，并发布到中心 beta 渠道；仅发布 GitHub Release 不会让中心更新器提供此版本。

这是早期预览版。全新机器安装、麦克风与编辑器兼容性、最低系统和内存要求，以及旧版本升级流程仍待验收。开发机器上的本地验收不代表所有编辑器均已验证。桌面加密同步的设备注册尚未完成。模型权重需单独下载，准备完成后在本机推理。本版不提供 Intel 或 Windows 安装包。

验证记录和限制见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。

## 0.1.0-alpha.5

### English

macOS Apple silicon (ARM64) preview, requiring macOS 14 or later.

- Add an independent **Allow beta updates** option in Settings → About. It defaults to off and is saved across restarts. Enabling it includes published prereleases for this platform; drafts remain excluded.
- Show an empty update channel as a normal state, distinguish full alpha versions, and discard pending results when the update channel changes. Downloads still use the built-in Ed25519 verification and MyGo installer.
- Include the committed improvements to spoken quantity formatting, technical spelling and caption alignment.

This is an early preview. System input-method activation, clean-machine microphone/editor compatibility, minimum-memory and old-to-new update acceptance remain open. Desktop encrypted sync enrollment is pending. Model weights are downloaded separately; inference runs locally after provisioning. This release includes no Intel or Windows installers.

See RELEASE-STATUS.md for evidence and SHA256SUMS for file verification. Older alpha builds without this switch still use the stable channel; install this version manually to enable beta updates.

### 中文

适用于 macOS Apple 芯片（ARM64）的预览版本，需要 macOS 14 或更高版本。

- 在“设置 → 关于”中新增独立的“允许测试版更新”选项，默认关闭，重启后保留。开启后可接收适用于当前平台的已发布测试版，始终排除草稿。
- 当前渠道暂无版本时显示正常状态；准确比较完整 alpha 版本号，切换渠道时清除旧结果。下载仍使用内置 Ed25519 签名验证及 MyGo 安装机制。
- 包含已提交的口语数字规范化、技术术语拼写和字幕对齐改进。

这是早期预览版。系统输入法激活、全新机器上的麦克风与编辑器兼容性、最低内存要求及旧版本升级流程仍待验收。桌面加密同步的设备注册尚未完成。模型权重需单独下载，准备完成后在本机推理。本版不提供 Intel 或 Windows 安装包。

验证记录见 RELEASE-STATUS.md，文件校验值见 SHA256SUMS。此前没有此开关的 alpha 版本仍使用稳定渠道，请手动安装本版后再开启测试版更新。
