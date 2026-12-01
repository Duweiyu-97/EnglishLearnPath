# 原版功能回归清单

范围以 v0.7.4 为基准：写作、口语、学习计划、个人语料、错题与单词、本地存储、AI 设置及双平台启动器。修复不得增加模块、资料库或改变原界面。

验收顺序固定为：原版功能回归 → 复现并修复报告故障 → Windows/macOS 自测 → 在本仓库维护测试规范及证据。

## 本次故障：返回日期不匹配

原实现把阶段内序号 weekday 同时描述成自然星期，并要求返回数组位置和日期逐字一致。周中开始、拆批或模型返回自然星期/日期格式变体时，合法日期也可能失败。复现入口为 plan-date-alignment 和 plan-date-browser；修复后由本地日历给出 requestedDays，每项明确 date、dayIndex 和 calendarWeekday，优先按日期对齐。重复、漏日、越界或序号冲突继续拒绝；格式重试带具体反馈，失败保留原计划。

计划时间由程序复核，明确的0次任务不被默认扩张；写作保存失败不能误标完成，编辑已完成稿保留原完成时间。原版界面文件与功能入口保持不变。

## 固定回归

| 固定项 | 怎么测 | 环境 / 入口 | 通过标准 |
| --- | --- | --- | --- |
| 原版范围 | 检查 HTML 路由、选择器与已移除接口；比较基准界面文件 | 两平台，static-smoke | 原版入口保持，未恢复已移除模块 |
| 计划日期 | 跨年、闰日、乱序、自然星期与阶段序号、缺失与重复日期 | 两平台，plan-date-alignment / plan-date-browser | 日期逐日连续；合法变体对齐，错误不覆盖旧计划 |
| 分批一致性 | 一至三年、截断缩批、上下文、取消、并发和写盘失败 | 两平台，speaking-writing-regression | 全部校验后保存；有界请求，失败保留已有计划 |
| 时间预算 | 明确0次重写、85/90分钟、弹性复盘、具体任务超时 | 两平台，speaking-writing-regression | 不额外扩张任务；本地核算，不能容纳则拒绝 |
| 写作保存 | 正文保存失败、完成状态保存失败、已完成稿再编辑 | 两平台，speaking-writing-regression | 不假完成；状态回滚，原完成时间保留 |
| 录音转写 | 模拟录音/转写/迟到响应/失败恢复与共同保存 | 两平台，speaking-writing-regression / whisper-client | 不串题，失败保留音频原稿，可恢复 |
| 报告与错题 | 独立报告、标注、原题快照、Markdown安全、错题收藏复习 | 两平台后台浏览器，markdown-review / correction-notebook | 重载一致；定位正确；失败不谎报成功 |
| 窄屏及长列表 | 原版页面1440/780/390宽度，延迟初始化后长错题本 | 两平台后台浏览器，ui-smoke | 表单可见、列表内部滚动；等实际页面激活后断言 |
| 后端 | 保存备份、未绑定保护、DPAPI/Keychain替身、AI协议、WAV限制 | 各平台原生Go，go test ./... / go vet ./... | 测试通过；跳过的真音频/交互项目单列 |
| 完整包 | 各系统构建、公开音频普通/Unicode路径、Mac架构和启动 | GitHub Actions；包内TestBundledWhisperPublicSample | 双平台原生验证通过才发布 |
| 实机授权 | 文件夹取消重开、麦克风拒绝恢复、Mac钥匙串/Safari/Intel | 对应实机人工 | 单独记录系统与实际结果，未测不算通过 |
| 真实AI | 合成短/长计划、Task 1图、Task 2、口语、语料增量 | 显式授权接口，独立测试数据 | 接口与重载正常，内容质量另行抽检，不上传个人历史 |

GitHub网页可直接编辑本清单；提交后由 Actions 执行固定回归。运行结果保存在 Actions，人工验收在 Issue 中引用用例与运行链接。

开发者可选执行：Node 22、Go 1.22+；npm ci，npx playwright install chromium，然后设置 ELP_BROWSER_CHANNEL=bundled 并运行 npm test。普通使用者无需在本机维护测试环境。


## Local transcription performance calibration

- Run `node tests/transcription-performance.cjs` with the installed Playwright runtime, and `go test ./...` in `launcher`.
- Without calibration, retain the existing compatible default: half the logical CPUs, capped at four threads (minimum one).
- Run local calibration using the embedded public 8-second speech fixture: warm up once, run each candidate twice, retain only increasing-thread settings with at least a 3% measured time reduction. Automatically enable and persist the fastest retained setting. One-core devices may offer only one setting.
- Verify slider changes persist across page reload and launcher restart; restore defaults without erasing benchmark results. A failed disk save must restore the control to the saved setting.
- Cancel a calibration during execution: child engine stops, the old config remains, and another transcription can start. Concurrent benchmark/transcription requests return 409. Foreign-origin mutation requests return 403. Invalid/unmeasured thread selections return 400.
- Simulate a high-thread engine exit: retry once using fewer threads and display the actual thread count plus retry notice. Never retry explicit cancellation or unsupported-instruction/runtime failures. Audio remains saved by the existing practice workflow.
- Run actual bundled Whisper transcription on the public fixture in ordinary and Unicode paths on Windows and native macOS. Verify real hardware speed separately from synthetic UI tests; synthetic timing data is not evidence of acceleration.
- Inspect settings at desktop and narrow widths; preserve all writing/speaking, storage, optional AI and review functions.
- Never use private recordings in repository fixtures or upload personal data. Native macOS execution requires a Mac and is not replaced by cross-compilation.


## Settings layout acceptance

Render all four settings sections together at 360, 768, 1440, and 2560 pixels and inside a 620-pixel panel on a wide viewport. Sections stack without horizontal overflow. Compare computed heading typography, input/button typography, padding and radii, and panel padding/background/radius/shadow against the existing shared components; settings must not define a separate visual system. Keep calibration, cancel, save/reload, rollback and default restoration tests. Version changed static assets, reload the existing user tab, and verify the actual loaded layout and shared typography.

Language normalization UI fixtures include two valid object-shaped entries so a five-of-six daily rotation always displays at least one. Assert normalization without assuming a specific calendar day or changing application rotation.
