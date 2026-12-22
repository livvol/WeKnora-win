# 本仓库的客制化改动

本仓库是 [Tencent/WeKnora](https://github.com/Tencent/WeKnora) 的个人 fork：`livvol/WeKnora-win`。
目标只有一个，给 Windows 用户提供可以直接用的发行包（桌面安装版、桌面绿色版、Web CLI 版）。
上游 `release-lite.yml` 的 Windows 构建只有 `workflow_dispatch`，官方 NSIS 模板也只装 exe 和 license，
装完是白窗口，所以 fork 侧的改动集中在「让 Windows 上能装、能跑、能升级」。

上游基准：`main`（以仓库根 `VERSION` 为准）。同步方式见 README 的「Windows release (fork)」，脚本是 `scripts/sync-release.py`。

**这份文档什么时候要改**：新增/移动了 fork 独有文件，或者改了已被 fork 改过的文件的行为。
满足其一就在同一个提交里补上对应的行或一节（`git commit --amend`），不额外开 `docs:` 提交。
提交号不写进来，`git log` 里有。纯本地的依赖 bump、文档错别字、构建脚本微调不用写。

## 速查

| 区域 | 主要文件 |
| --- | --- |
| 发布流水线 | `.github/workflows/release-windows.yml`、`.github/workflows/app.yml`、`.github/workflows/desktop-windows.yml` |
| 同步发版脚本 | `scripts/sync-release.py`、`scripts/test_sync_release.py` |
| Windows 目录约定 | `cmd/desktop/desktop_layout.go`、`cmd/desktop/main.go`、`cmd/desktop/desktop_logging.go` |
| 安装器 | `cmd/desktop/build/windows/installer/project.nsi` |
| 应用内更新 | `cmd/desktop/update.go`、`cmd/desktop/update_installed_*.go` |
| 数据目录设置 | `cmd/desktop/desktop_datadir*.go`、`app.go`、`prefs*.go`、`frontend/src/views/settings/components/DataDirectorySetting.vue` |
| 文档与仓库杂项 | `README.md`、`README_CN.md`、`.gitignore`、`cmd/desktop/wails.json` |
| jieba 词典随包分发 | `internal/types/jieba_cgo.go`、`release-windows.yml`、`project.nsi`、`.gitignore` |
| 桌面端外链拦截 | `cmd/desktop/main.go`、`frontend/src/views/chat/components/AgentStreamDisplay.vue` |
| anydoc 解析引擎 | `scripts/build-anydoc-lib.sh`、`third_party/anydoc-go/anydoc.go`、`release-windows.yml` |
| IM 附件完整性校验 | `internal/im/attachment_integrity.go`、`internal/im/attachment_document.go`、`internal/im/wechat/attachment_verify.go`、`internal/im/wechat/adapter.go`、`internal/im/wechat/crypto.go`、`internal/im/wechat/longpoll.go`、`internal/im/service.go`、`internal/im/wechat/attachment_integrity_test.go` |
| Windows 文件框闪退 | `third_party/go-webview2/pkg/edge/chromium.go`、`go.mod`、licenses/go-webview2-MIT.txt、THIRD_PARTY_NOTICES.md |
| 最小化到托盘（Windows） | `cmd/desktop/tray_state.go`、`tray_windows.go`、`tray_other.go`、`tray_test.go`、`cmd/desktop/assets/tray.ico`、`main.go`、`app.go`、`update.go`、`project.nsi`、`go.mod`、`go.sum`、`app.yml`、`release-windows.yml`、`THIRD_PARTY_NOTICES.md`、`licenses/systray-Apache-2.0.txt` |

## 1. 发布流水线

| 文件 | 偏离上游 | 为什么 |
| --- | --- | --- |
| `.github/workflows/release-windows.yml`（新增） | 推 `win-v*` tag 触发，或在 Actions 页手填同一 tag 重发（资产 `--clobber` 覆盖）。`meta`（ubuntu）解析并校验 tag → `desktop` / `cli`（windows-latest）产出 6 个资产 → `release`（ubuntu）复核内容与 sha256 后发布 | 上游 `release-lite.yml` 只能手动触发，且打包脚本不带 Windows 运行资源 |
| `.github/workflows/desktop-windows.yml`（新增） | windows-latest 上 `go vet` + `go test -tags "desktop,sqlite_fts5" ./cmd/desktop`；`paths` 覆盖 `cmd/desktop/**`、`third_party/go-webview2/**`、`go.mod`、`go.sum`、`frontend/public/favicon.ico` 和它自己。cgo 与 `sqlite3.h` 的准备步骤同 `release-windows.yml` | Windows 专属文件（`tray_windows.go`、`desktop_datadir_windows.go`）和 cgo 依赖在 ubuntu 的 `verify` job 里从不编译，否则要等 `win-v*` 发版才发现 |
| `.github/workflows/app.yml` | 触发路径增加 `scripts/sync-release.py`、`scripts/test_sync_release.py`、`project.nsi`、`cmd/desktop/assets/**`、`frontend/public/favicon.ico`；新增步骤 `python3 scripts/test_sync_release.py` | 上游活跃文件，只加最小增量；Windows 专属检查放独立文件，不要再塞回这里 |
| `scripts/sync-release.py` | 检查在 `main`、工作区干净、有 `upstream`（没有就加）→ `git fetch upstream` + `git merge upstream/main`，有冲突就停下等人解决后重跑 → 写 `VERSION`（带参数就写，不带读现值，必须是纯数字 `x.y.z`）→ 同步 `wails.json` 的 `info.productVersion`（仅不等时改写，保留原行尾）→ 有改动才提交 `chore: bump version to <ver>` → 先 push `main`，再打并 push `win-v<ver>` | 一条命令走完「合上游到出 tag」；无改动时不提交，否则 `git commit` 返回非零会被当成致命错误 |
| `scripts/test_sync_release.py` | mock 覆盖失败路径，不执行真 git 命令 | 发版脚本写错代价高 |

`release-windows.yml` 里几处不能顺手简化的地方：

- 原生 Windows + CGO 构建（sqlite3、sqlite-vec、DuckDB），不能从 Linux 交叉编译。
- 用 `wails build` 时**不传** `-o`，让 wails 自己补 `.exe`。
- sqlite-vec 的 cgo 需要 `sqlite3.h`，仓库里没有，CI 把 `mattn/go-sqlite3` 的
  `sqlite3-binding.h` 复制成 `sqlite3.h` 并加 `-I`。
- 构建时注入 `-X main.updateRepo=<owner>/<repo>`，否则应用内更新会去查上游 release。
- 发布前校验 `VERSION` 与 tag 一致且为纯数字 `x.y.z`（NSIS 的 `VIProductVersion` 要求）。
- 每个资产附一份 `<asset>.sha256`，供更新器在运行安装包前校验。
- Release notes 在该 workflow 里用 heredoc 生成，中文，含「下载哪个 / 桌面版通用行为 / 安装版 / 绿色版 / Web CLI / 目录必须包含的文件 / 数据位置 / 已知限制」。

## 2. Windows 目录约定

| 内容 | 默认位置 |
| --- | --- |
| 程序目录 | `%LOCALAPPDATA%\Programs\WeKnora Lite`（安装时可改） |
| 数据库 | `%LOCALAPPDATA%\WeKnora Lite\data\weknora.db` |
| 上传文件 | `%USERPROFILE%\.weknora\data\files` |

改成自定义数据目录后，数据库和上传文件一起搬到 `<root>\weknora.db` 和 `<root>\files\`。

为什么数据库不放在程序目录：安装器免管理员，且卸载器 `RMDir /r $INSTDIR` 会连库一起删。
放在 `%LOCALAPPDATA%\WeKnora Lite` 这个同级目录，升级、重装、卸载都不会动数据。

| 文件 | 偏离上游 |
| --- | --- |
| `cmd/desktop/desktop_layout.go`（新增） | `desktopInstallDirName`、`windowsDesktopDataRoot()`（优先 `%LOCALAPPDATA%`，缺失时回落 `os.UserConfigDir`）、`desktopLocalFilesDir`、`resolveDesktopDataPath`。这些 helper 从 `main.go` 挪出来，因为 `bindings` 构建不包含 `main.go` |
| `cmd/desktop/main.go` | `configureDesktopStorage` 增加 Windows 分支（`configureWindowsDesktopStorage`）；`runtime` 改名 `goruntime` 以避开 `wailsRuntime` 之外的同名冲突；`migrateLegacyDesktopData` 在 `os.Rename` 跨卷失败时改为 copy 再删 |

## 3. 安装器（`project.nsi`）

- `!define REQUEST_EXECUTION_LEVEL "user"`：按用户安装，不弹 UAC，静默 `/S` 升级才有可能跑通。
- `InstallDir "$LOCALAPPDATA\Programs\WeKnora Lite"`，加 `InstallDirRegKey HKCU`，
  让用户的静默升级装回自己选过的目录。
- 额外安装运行资源：`web/`、`config/`、`migrations/sqlite/`、`.env`（来自 `.env.lite.example`）。
  缺任何一个都会白窗口或启动失败，上游模板只装 exe 和 license。
- `.env` 用 `SetOverwrite off` 写入，升级不覆盖用户已经改过的配置。
- 卸载信息写 HKCU：wails 模板写 HKLM，免管理员安装时会被静默拒绝，
  结果是「设置 → 应用」里看不到卸载项。同时写 `Software\WeKnora Lite\InstallLocation`。
- 卸载删除 HKCU 的卸载键与 `InstallLocation`，但保留 `%LOCALAPPDATA%\WeKnora Lite` 下的数据。

## 4. 应用内更新（`cmd/desktop/update.go`）

| 改动 | 原因 |
| --- | --- |
| `updateRepo` 变量（构建时 `-X` 注入） | 上游 release 不挂安装包，fork 必须查自己的 release |
| `normalizeReleaseTag` | `win-v0.9.1` 归一成 `v0.9.1`，否则 `semver.IsValid` 不过，永远「已是最新」 |
| `findBestAsset` 先剔除 `*.sha256` | sidecar 名字里也有 `win`/`amd64`，会被当成待下载的二进制 |
| `findBestAsset` 在 Windows 上优先 `.exe` | 同名规则下 zip 不能响应 `/S`，装不上 |
| `releaseChecksum` + SHA-256 校验 | 执行安装包前校验，sidecar 缺失或读不出就拒绝安装 |
| 下载超时 15 分钟、上限 512MB | 原实现用 `http.Get` 无超时，可能挂死或写满临时盘 |
| 临时文件名带纳秒时间戳，失败时清理 | 避免捡到上次残留的文件，以及并发检查互相覆盖 |
| 更新 bat 增加 `errorlevel` 分支 | 静默安装失败时保留校验过的安装包并提示，不再静默失败 |
| `selfUpdateSupported` | 只给安装版静默自更新；绿色版改为打开 release 页面，避免在 `Programs` 里多装一份 |
| `applyUpdateAndRestart` 返回 bool | 让调用方只在成功交接后放弃清理临时文件 |

`selfUpdateSupported` 的判定（`update_installed_windows.go`）：程序目录里有 `uninstall.exe`，
且 HKCU `Software\WeKnora Lite\InstallLocation` 与当前 exe 目录指向同一个目录（`os.SameFile`），
且卸载项的 `UninstallString` 指向这个 `uninstall.exe`。只认路径不够，安装目录整个复制出来也能跑。

## 5. 数据目录设置（Settings → General → Data directory）

仅 Windows 显示（`desktopDataDirSupported()`），macOS 保持 Application Support 布局。

### 后端

- `cmd/desktop/desktop_datadir.go`：布局解析、目录校验、迁移拷贝、清单式清理；状态快照额外带
  `ActiveDBPath`、`DefaultDBPath`、`DefaultFilesDir`，页面能直接显示完整的数据库文件与默认上传目录。
  - 迁移在启动时、打开数据库之前执行，SQLite 不能在连接活跃时搬家。
  - 每个文件先写 `.wk-copy` 再校验（数据库比 SHA-256，上传目录比文件数与总字节），通过后 rename 就位。
  - 失败回滚本次写入的部分，继续用旧目录；目标目录已有 `weknora.db` 时直接接管，不覆盖。
  - 清理只删迁移清单里记录过的文件，绝不递归删除用户选的目录；活动库不在固定盘时不提供清理。
- `cmd/desktop/desktop_datadir_windows.go`：`GetDriveTypeW` 区分固定盘 / 可移动盘 / 网络盘。
- `cmd/desktop/prefs.go`：新增 `data_dir`、`active_db_path`、`active_db_dir`、`active_files_dir`、
  `legacy_data_dirs`、`legacy_data_files`、`legacy_data_bytes`、`data_dir_error`。
  `saveDesktopPrefs` 改为临时文件 + 原子替换（`prefs_replace_windows.go` 用 `MoveFileEx`）。
- `cmd/desktop/app.go`：对外暴露 `GetDesktopDataDirState`、`HasDesktopDataDirExistingLibrary`、
  `SetDesktopDataDir`、`PickDesktopDataDir`、`CleanDesktopLegacyData`；目录选择器抽成 `pickDirectory`。

### 前端

- `frontend/src/views/settings/components/DataDirectorySetting.vue`：展示当前数据库文件、上传文件目录、
  待重启提示、迁移后旧数据清理入口；新目录只在尚未生效（`PendingRestart`）时显示，避免和当前数据库目录重复；
  默认位置同时列出默认数据库文件与默认上传文件目录（默认布局这两处并不在同一目录）。目录校验失败时 Go 侧返回的是错误码
  （`required`、`networkShare`、`programDir` 等），组件把它映射成 `settings.dataDirectory.errors.<code>`，
  映射不到时原样显示详情（迁移类错误走这条）。
- `frontend/src/views/settings/GeneralSettings.vue`：在 Lite 模式下挂载。
- 6 个语言的 `settings.ts` 增加 `settings.dataDirectory.*`，含 `errors` 一组错误码文案。
  这些键是运行时拼出来的，所以 `frontend/src/i18n/localeKeyAudit.ts` 的 `EXTRA_PREFIXES`
  里登记了 `settings.dataDirectory.errors.`，否则剪枝会删掉它们；`localeKeyAudit.test.ts` 有对应断言。
- `frontend/src/wailsjs/go/main/{App.d.ts,App.js,models.ts}` 为 wails 生成的绑定，重新生成时不要手改。

## 6. 文档与仓库杂项

- `README.md` / `README_CN.md`：顶部 fork 说明 + 「Windows 发版（fork）」章节。
- `.gitignore`：放行 `.env.lite.example`。
- `cmd/desktop/wails.json`：`productVersion` 由发版脚本维护，等于 `VERSION`。

## 7. 合并上游时的冲突热点

| 文件 | 为什么容易冲突 | 处理建议 |
| --- | --- | --- |
| `cmd/desktop/build/windows/installer/project.nsi` | 整个 `Section` 段落被改写，上游模板一升级就冲突 | 保留 fork 的 user 级安装 + 运行资源，以及安装/卸载 Section 开头 `taskkill` 旧进程的两段 `nsExec::Exec`，逐段对照上游新增内容 |
| `cmd/desktop/main.go` | `configureDesktopStorage` 加了 Windows 分支；`main()` 开头多一行 `exitIfAlreadyRunning()`，信号处理 goroutine 多一行 `markDesktopQuit()`，`wails.Run` 选项里多 `OnBeforeClose` 和末尾单独一组的 `SingleInstanceLock: singleInstanceLock()` | 保留 Windows 分支、单实例早测、信号退出标记、`OnBeforeClose` 与 `SingleInstanceLock`，macOS 部分跟随上游 |
| `cmd/desktop/update.go` | 上游也有自更新逻辑 | 保留校验、sidecar 过滤、安装版判定、Windows 分支 `runtime.Quit` 前的 `markDesktopQuit()`，以及生成 `.bat` 里等待旧进程退出的循环（原为固定 `timeout /t 2`），其余跟随上游 |
| `cmd/desktop/prefs.go` | 新增字段 + 原子写 | 字段只增不改，写入逻辑保留 fork 版本 |
| `frontend/src/i18n/locales/*/settings.ts` | 上游会在同一对象里加键 | 只保留 `dataDirectory` 段，其余按上游 |
| `cmd/desktop/prefs_test.go`、`cmd/desktop/desktop_env_test.go` | 上游测试按 macOS 写死路径，fork 改成跨平台 | 保留「宿主绝对路径」与两处 macOS 专用跳过 |
| `.github/workflows/app.yml` | 触发路径与步骤列表 | 把 fork 增量重新加到上游列表里（托盘相关的 Windows 检查在独立的 `desktop-windows.yml`，不要再塞回本文件） |
| `cmd/desktop/app.go` | 上游会改 `startup`/`shutdown`；fork 在这里各有托盘调用，另有 §5 的绑定 | 保留 `startup` 里的 `startDesktopTray(ctx)` 和 `shutdown` 开头的 `stopDesktopTray()`，其余跟随上游 |
| `go.mod`、`go.sum` | 上游几乎每次发版都增删依赖，与 fork 的 `github.com/energye/systray` 同处一个 require 块 | 保留 `github.com/energye/systray` 及 `go.sum` 对应两行（它的 `godbus/dbus/v5` 依赖上游已有），其余跟随上游；冲突解决后跑 `go mod tidy`，再用 `desktop-windows.yml` 确认 |

`desktop_datadir*.go`、`desktop_layout.go`、`tray_windows.go`、`tray_other.go`、`tray_state.go`、`tray_test.go`、`assets/tray.ico`、`sync-release.py`、`release-windows.yml`、`desktop-windows.yml`、`licenses/systray-Apache-2.0.txt` 是新增文件，正常不会冲突。

## 8. 发版后回归清单

- [ ] 四个 job 全绿，Release 里 6 个资产齐全（setup.exe、桌面 zip、CLI zip，各带 `.sha256`）。
- [ ] 安装 setup.exe 不弹 UAC，装到 `%LOCALAPPDATA%\Programs\WeKnora Lite`，快捷方式建好。
- [ ] 首次启动出界面（不是白窗口），About 版本号等于 `VERSION`，`%LOCALAPPDATA%\WeKnora Lite\data\weknora.db` 生成。
- [ ] 三种产物（安装版 / 绿色版 / Web CLI）在没装 Go、没有 module cache 的干净 Windows 机器上都能启动（词典随包，不 panic）。
- [ ] 改过 `.env` 后覆盖安装，内容仍在。
- [ ] 「设置 → 应用」里能看到卸载项；卸载后数据目录保留。
- [ ] 设置里改数据目录到其他盘，重启后库和上传文件都在，页面出现旧数据清理入口，点击后旧目录被清空。
- [ ] 指向一个已有 `weknora.db` 的目录时，接管而不是覆盖。
- [ ] 绿色版解压即用，`Check for Updates...` 打开 release 页面而不是静默安装。
- [ ] 设置页「解析引擎」里 anydoc 可用，上传电子版 docx/xlsx/pptx 能本地解析（桌面版与 CLI 版）。
- [ ] 桌面端 `href="#"`、相对路径、`/platform/...` 同源链接在 webview 内处理；聊天消息 / wiki 抽屉里的外部网页引用仍打开系统浏览器。
- [ ] 点窗口关闭按钮后窗口消失、托盘图标还在（图标是 WeKnora 图标，不是空白/默认图标）；左键/菜单「Show WeKnora Lite」能恢复窗口，最大化过的窗口恢复后仍最大化。
- [ ] 托盘菜单「Quit WeKnora Lite」真正退出进程，内嵌后端一并停止（任务管理器里没有残留）。
- [ ] 托盘常驻时点「检查更新」并应用，安装脚本能正常替换并重启（`markDesktopQuit` 生效）。
- [ ] 窗口藏在托盘时再双击快捷方式：不出现第二个托盘图标/进程，原窗口恢复并置前；刚启动就立刻再点一次也不会出现第二个进程或迁移报错。
- [ ] 托盘常驻时直接覆盖安装和直接卸载：旧进程被 installer/uninstaller 强制结束，安装/卸载完整成功（强制结束不删托盘图标，图标可能留到鼠标划过才消失）。
- [ ] 托盘常驻时退出应用，通知区域图标立即消失（不靠鼠标划过才消失）。
- [ ] 升级后自动重启的新进程正常起来（不会因为旧进程还没退完被单实例锁拦下）。
- [ ] 无托盘的构建（macOS）关闭窗口行为不变。

## 9. 已知限制

- 未做代码签名，SmartScreen 会拦，release notes 已说明。
- 只构建 Windows x64，ARM64 未出包。
- 绿色版不自动更新，设计如此。
- 卸载保留用户数据，要彻底清理需手动删 `%LOCALAPPDATA%\WeKnora Lite`。
- 改数据目录需要重启，不做运行时热搬。
- 数据目录设置只在 Windows 提供。
- 最小化到托盘只在 Windows 提供，macOS 关闭窗口仍是退出；托盘行为固定为「关闭即隐藏」，无设置开关。
- 单实例锁只在 Windows 启用（`main()` 开头的早期互斥量 + Wails 内置的 `SingleInstanceLock`）：安装版、绿色版、`wails dev` 共用同一个 `UniqueId`，因此不能同时运行；开发时若已装应用在运行，`wails dev` 会把已装实例的窗口唤到前台然后自己退出。第二实例的命令行参数只用来唤醒已有窗口，不做转发。macOS/Linux 未启用。
- 第二次启动若发生在首实例还没进入 Wails 消息循环的极短窗口内，第二进程仍会立即退出（不会等到首实例窗口出现后再唤醒）；首实例窗口会按正常启动流程自行显示。
- 不自动跟进上游，同步和发版都由人触发。

## 10. 本机一次性设置

`gh` 在多 remote 且存在名为 `upstream` 的 remote 时，会把 base repo 解析成 `Tencent/WeKnora`，
于是 `gh release`、`gh run`、`gh pr` 这类命令默认打到上游（写 `-R` 才能打到本 fork）。
两种修法：

- 整个机器：`git config --global remote.origin.gh-resolved base`，新 clone 也生效（已验证）。
- 单个 clone：`gh repo set-default livvol/WeKnora-win`，只写进该仓库的 `.git/config`。

撤销机器级设置：`git config --global --unset remote.origin.gh-resolved`。
现在本机用的是机器级设置，`.git/config` 里不再写这条。

## 11. jieba 词典随包分发（修复 Windows 启动 panic）

### 问题

`gojieba` 用 `runtime.Caller` 推导词典路径，编译后写死成构建机的 Go module cache 路径
（`C:/Users/runneradmin/go/pkg/mod/github.com/yanyiwu/gojieba@v1.4.7/deps/cppjieba/dict/...`）。
用户机器上没有这个目录，`internal/types` 的包初始化（`var Jieba = newJieba()`）直接 panic：
`Dictionary file does not exist: C:/Users/runneradmin/...`，表现为“装完双击没反应”。

上游的 `JIEBA_DICT_DIR`（PR #1627）只是给自部署用户的可选覆盖入口，不设置就退回默认路径，
解决不了桌面安装包的默认启动问题。

### 修复

- `internal/types/jieba_cgo.go`：`JIEBA_DICT_DIR` 未设置时，先到 exe 同目录的 `dict\` 下找五个词典文件
  （`jieba.dict.utf8` / `hmm_model.utf8` / `user.dict.utf8` / `idf.utf8` / `stop_words.utf8`），
  齐全就用；否则退回 `gojieba.NewJieba()`（行为同上游，不影响 Linux/macOS 与显式 env 覆盖）。
- `.github/workflows/release-windows.yml`：desktop / cli 两个 job 各加 “Provide jieba dictionaries” 步骤，
  从 `go list -m -f '{{.Dir}}' github.com/yanyiwu/gojieba` 的 module cache 把词典拷到仓库根 `dict/`；
  便携包 `cp -r dict` 一起带走；发布前校验 `dict/jieba.dict.utf8` 必须存在于 zip 内。
- `cmd/desktop/build/windows/installer/project.nsi`：安装器额外安装 `dict\`，与 web/config/migrations/.env 并列。
- `.gitignore`：`dict/` 是发版时生成物，不入库。

## 12. 桌面端外链拦截只识别跨源链接（修复「去配置」跳系统浏览器）

### 问题

`cmd/desktop/main.go` 注入的 `dragHandlerJS` 用 `a.href`（DOM 里永远是解析后的绝对 URL）判断是否外链，
把 `href="#"` 这类同源链接也当成外链，用 `BrowserOpenURL` 打开到系统浏览器；`wails.localhost` 只在
Wails webview 内可解析，系统浏览器打不开。典型表现：智能体未就绪提示里的「去配置」链接点了之后，
系统浏览器打开 `http://wails.localhost/platform/creatChat#`，页面无法访问。

`frontend/src/views/chat/components/AgentStreamDisplay.vue` 里 `handleWikiDrawerClick` 与 `onRootClick`
也用 `aEl.href.startsWith('http://')` 判断，聊天内容 / wiki 抽屉里的同源链接同样会被误判。

### 修复

- `cmd/desktop/main.go`：`dragHandlerJS` 增加 `isExternalURL()`，只对跨源链接调用 `BrowserOpenURL`；
  `window.open` 覆盖逻辑同步收紧。
- `frontend/src/views/chat/components/AgentStreamDisplay.vue`：增加 `isExternalLinkHref()`，
  `handleWikiDrawerClick` 与 `onRootClick` 改用跨源判断。

## 13. Windows 发行包启用 anydoc 解析引擎

### 背景

anydoc 是进程内 Office 解析引擎（Rust 静态库 + `anydoc` build tag），标准版 Docker 镜像默认带
（`WITH_ANYDOC=1`）。fork 的 Windows 发行流水线此前不带 `anydoc` tag，也不编译 Rust 归档，
桌面版 / CLI 版里 anydoc 显示为不可用，电子版 Word/PPT/Excel 在本地没有进程内解析器。

### 改动

- `scripts/build-anydoc-lib.sh`：新增 `x86_64-pc-windows-gnu` 目标（→ `windows_amd64/libanydoc_go.a`）。
  用 gnu 而非 msvc 目标的原因：CI 的 cgo 走 mingw gcc，`-lanydoc_go` 按 GNU 约定找 `libanydoc_go.a`；
  msvc 目标产 `anydoc_go.lib`，与 mingw ld 不匹配。
- `third_party/anydoc-go/anydoc.go`：`#cgo windows,amd64` 补上 Rust std 在 Windows 需要的系统库
  （`-lbcrypt -ladvapi32 -luserenv -lntdll -lws2_32 -lsynchronization`，其中 synchronization 提供
  `WaitOnAddress`/`WakeByAddress*` futex 符号），对齐 Linux 侧 `-lm -lstdc++ -ldl -lpthread` 的写法。
- `.github/workflows/release-windows.yml`：desktop / cli 两个 job 在构建前用
  `dtolnay/rust-toolchain@stable` 装 `x86_64-pc-windows-gnu` target，跑 `build-anydoc-lib.sh`，
  build tag 加上 `anydoc`（`desktop,sqlite_fts5,anydoc` / `sqlite_fts5,anydoc`）；并用
  `actions/cache@v4` 缓存 `~/.cargo/registry`、`~/.cargo/git`、`third_party/anydoc-go/target`
  （key 取 Cargo.lock/Cargo.toml/构建脚本哈希，rustc 版本变化时按 fingerprint 自动重建）。
- 未加 `anydoc` 的构建（如 `go test -tags desktop,sqlite_fts5 ./cmd/desktop`）仍走 stub，不需要 Rust 归档。

### 已知风险 / 待验证

- cbindgen（build.rs 的 build-dependency）需要 libclang，Windows runner 上没有；build.rs 对 cbindgen
  失败只告警不报错，committed 的 `include/anydoc.h` 是权威，所以不影响构建。
- Rust gnu 目标链接靠 `CARGO_TARGET_X86_64_PC_WINDOWS_GNU_LINKER/AR` 指到 choco mingw 的无前缀 gcc/ar。
- Go 链接器在 Windows 上同样会扫描 `#cgo LDFLAGS` 归档并拒绝 `.llvmbc` 段（实测复现）；
  `strip_llvm_lto_sections` 原用 readelf 探测段，只认 ELF、读不出 Windows 的 COFF 归档，
  已改为 objdump（同时支持 ELF/COFF），用 objcopy 整体剥掉 `.llvm*` 段，本机已验证通过。
- 首次验证以 workflow_dispatch 跑一次 `release-windows.yml`，观察 Rust 编译与最终链接是否通过。

## 14. 最小化到托盘（Windows）

关闭主窗口不再退出，而是隐藏到 Windows 通知区域；托盘菜单提供「Show WeKnora Lite」和
「Quit WeKnora Lite」，左键单击/双击图标也能恢复窗口。没有设置开关，行为固定。

### 改动

- `cmd/desktop/tray_state.go`（新增）：`trayReady` / `trayQuitRequested` / `desktopCtx` 原子状态、
  `shouldHideOnClose()`、`markDesktopQuit()`、`storeDesktopContext()` / `currentDesktopContext()`。
  跨平台，因此能在现有 ubuntu CI 里覆盖状态机；Wails context 用 atomic 发布，避免托盘/第二实例
  goroutine 无同步读取 `App.ctx`。
- `cmd/desktop/tray_windows.go`（新增）：
  - `exitIfAlreadyRunning()`（在 `main()` 最开头调用）：用独立命名互斥量
    `WeKnoraLiteDesktop-early-instance` 提前判断是否已有实例，命中就按 Wails v2.12.0 的
    `WM_COPYDATA` 协议（class `wails-app-weknora-lite-desktop-sic` / title `...-siw` /
    `dwData=1542`）唤醒已有窗口后退出。不能提前占用 Wails 自己的互斥量，否则 Wails 会跳过创建
    接收第二实例消息的隐藏窗口。这样第二进程不会打开 SQLite、跑迁移或抢端口。
  - `singleInstanceLock()` 返回 Wails 的 `SingleInstanceLock`（`UniqueId` `weknora-lite-desktop`，
    `OnSecondInstanceLaunch` 调 `showMainWindowFromTray`）；Wails 在 `wails.Run` 里再兜一层。
  - `startDesktopTray`：发布 ctx；按 systray 的固定命名（md5(tray.ico)）删掉 `%TEMP%\systray_temp_icon_<md5>`
    旧缓存（否则被中断留下的截断文件会让 `LoadImage` 永远失败、图标空白）；点击/双击回调在
    `systray.Run` 之前注册；goroutine 里先 `runtime.LockOSThread()` 再 `systray.Run`，
    `onExit` 关闭 `trayExited`。
  - `onTrayReady`：`SetIcon` + `SetTooltip` + 两个菜单项，最后才置 `trayReady`。
  - `beforeClose`（接 `OnBeforeClose`）：`shouldHideOnClose()` 为真时 `WindowHide` 并返回 true。
  - 恢复窗口只用 `WindowShow`（已处理最小化并置前）；不叠 `WindowUnminimise`，后者发 `SC_RESTORE`
    会把最大化窗口还原成普通尺寸，还会用跨线程 `SendMessage` 卡住托盘线程。
  - `stopDesktopTray`：不再用 `trayReady` 守卫 `systray.Quit()`（图标在 `onTrayReady` 之前就已加入
    通知区域，守卫会漏删）；等 `trayExited`（最多 500ms）后再删临时图标文件，避免留下幽灵图标。
  - `go:embed assets/tray.ico`：拷自 `frontend/public/favicon.ico`（16x16 + 32x32 32bpp 的
    BMP/DIB 帧；systray 用 `LR_DEFAULTSIZE` 加载 32px 再由系统缩放）。
- `cmd/desktop/tray_other.go`（新增）：非 Windows 的空实现，`beforeClose` 返回 false 关闭即退出，
  `exitIfAlreadyRunning` 返回 false，`singleInstanceLock` 返回 nil（不改 macOS 行为）。
- `cmd/desktop/tray_test.go`（新增）：状态机（含 `markDesktopQuit()`）、ctx 发布、单实例锁只在 Windows
  生效且 `UniqueId` 固定为 `weknora-lite-desktop`、`assets/tray.ico` 与
  `frontend/public/favicon.ico` 字节一致且含 16/32px 32bpp BMP/DIB 帧（PNG 压缩帧会让
  `LoadImage` 失败）。
- `cmd/desktop/app.go`：`startup` 里 `startDesktopTray(ctx)`，`shutdown` 开头 `stopDesktopTray()`。
- `cmd/desktop/main.go`：`main()` 开头 `if exitIfAlreadyRunning() { return }`；信号处理 goroutine
  里 `markDesktopQuit()`（否则 `wails dev`/控制台构建按 Ctrl+C 会被 `beforeClose` 拦成隐藏窗口）；
  `wails.Run` 选项加 `OnBeforeClose: app.beforeClose`，并在结构体末尾单独一组加
  `SingleInstanceLock: singleInstanceLock()`（放末尾是为了 gofmt 不重排上面整段字段，减少与上游的 diff）。
- `cmd/desktop/update.go`：Windows 更新分支 `runtime.Quit` 前调 `markDesktopQuit()`——`runtime.Quit`
  也会走 `OnBeforeClose`，不标记的话更新会被托盘拦成「隐藏窗口」。生成的 `.bat` 把固定
  `timeout /t 2` 换成最多 30 秒轮询等待旧 exe 退出再跑安装器（单实例锁启用后，旧进程若仍在，
  新进程会被拦下并退出，更新后应用就起不来）。
- `cmd/desktop/build/windows/installer/project.nsi`：安装 Section（`wails.files` 之前）和卸载
  Section 开头各加一次 `nsExec::Exec '"$SYSDIR\taskkill.exe" /IM "${PRODUCT_EXECUTABLE}" /F'` + `Pop $0`。
  关闭窗口只隐藏到托盘，旧进程可能仍在运行，否则覆盖安装/卸载删不掉 exe。
- `go.mod` / `go.sum`：新增直接依赖 `github.com/energye/systray v1.0.3`（Apache-2.0）；它的
  `godbus/dbus/v5` 依赖仓库里原本就有（indirect）。
- `THIRD_PARTY_NOTICES.md`、`licenses/systray-Apache-2.0.txt`、`scripts/check-license-bundle.sh`：
  补齐 systray 的 Apache-2.0 许可文本与 notice 条目，并把该文件纳入 bundle 非空检查。
- `.github/workflows/release-windows.yml`：release notes 新增「桌面版通用行为（安装版 / 绿色版）」，
  写明关闭隐藏到托盘、托盘/菜单 Quit 退出、单实例。

## 15. IM 附件完整性校验与桌面端解析

- 新增 fork 文件 `internal/im/attachment_integrity.go`、`attachment_document.go`、`internal/im/wechat/attachment_verify.go`、
  `internal/im/wechat/attachment_integrity_test.go`：校验、提示与桌面端解析逻辑放在新文件里，上游文件只保留调用点改动，便于后续合并。
- `internal/im/wechat/longpoll.go` / `adapter.go` / `crypto.go`（上游文件，fork 修复）：
  - `file_item.md5` 与 `len` 纳入 `IncomingMessage`，解密后校验明文长度与 MD5；两项只在平台下发时生效，缺失则跳过
    （图片消息两者都没有，只剩 PKCS#7 padding 校验兜底）。PKCS#7 padding 非法直接报错，不再静默接受错误密钥解出的乱码。
  - 校验失败统一返回 `im.ErrAttachmentCorrupt`，`internal/im/service.go` 给用户明确提示（文案不点名具体平台），且不会把坏文件写入知识库。
    触发场景是微信 iLink CDN 对重复文件复用旧密文但下发新的随机 `aes_key`（Tencent/openclaw-weixin#193），
    客户端无法解密，只能拒绝并提示改名/重新保存后重发。
- `internal/im/service.go` / `internal/im/attachment_document.go`：IM 附件解析改走 `docparser.NewReader` 的引擎选择
  （`types.DefaultParserEngine`，并把选中的引擎写进 `ReadRequest.ParserEngine`），docx/xlsx/pptx 等在桌面版走进程内 anydoc。
  首次解析失败（含返回 `result.Error`）或没有结果时按引擎回退：非 anydoc 引擎回退 anydoc（任何 anydoc 支持的格式，含 PDF），
  anydoc 引擎回退已连接的 docreader（保持服务端版本在 anydoc 拒绝文件时的原有解析能力）；多次尝试的错误用 `errors.Join` 保留分类。
  这套 anydoc 回退目前只在 IM 路径有，网页对话和知识库入库仍是原逻辑。此前直接调用 gRPC `DocumentReader`，
  桌面版没有 docreader 服务，所有非 simple 格式在 IM 里必然解析失败。

## 16. Windows 文件选择框闪退（Wails go-webview2 focus）

- 现象：Windows 11 + WebView2 `159.x` 下，知识库点击上传文件/文件夹，选完文件或文件框关闭后桌面进程直接退出。
- 根因：Wails v2.12.0 依赖的 `go-webview2 v1.0.22` 在 `Chromium.Focus()` 中把
  `ICoreWebView2Controller.MoveFocus` 的失败交给 `errorCallback`，后者直接 `os.Exit(1)`。
  原生文件框会先禁用宿主窗口，Windows 可能在窗口重新启用前投递 `WM_SETFOCUS`，WebView2 以
  `E_INVALIDARG` 拒绝 `MoveFocus`，于是必现退出（wailsapp/wails#6745）。
- 修复：把 `go-webview2 v1.0.22` 原样放入 `third_party/go-webview2`，用 `go.mod`
  `replace github.com/wailsapp/go-webview2 => ./third_party/go-webview2` 指向本地；
  `pkg/edge/chromium.go` 的 `Focus()` 增加 controller 空判断，并把 `MoveFocus` 失败改为
  `log.Printf`（不再走 `errorCallback`/退出）；`cmd/desktop/desktop_logging.go` 把标准库 `log` 重定向到
  `logs\webview2.log`，否则 `-H windowsgui` 下这条诊断看不到。
- 构建/CI：`.github/workflows/desktop-windows.yml` 的 `paths` 加 `third_party/go-webview2/**`；
  `.github/workflows/app.yml` 的触发路径和 gofmt 检查都排除 `third_party/go-webview2/**`
  （上游源码本身未 gofmt，不要格式化它，否则违背「原样放入」）。
- 许可：`third_party/go-webview2/LICENSE` 已复制为 `licenses/go-webview2-MIT.txt`，
  `scripts/check-license-bundle.sh` 的非空检查已收录，`THIRD_PARTY_NOTICES.md` 记录了修改。
- 退场条件：等 Wails 上游合入 #6748 并发版后，删除 `go.mod` 的 replace、`third_party/go-webview2/`、`licenses/go-webview2-MIT.txt` 和 `THIRD_PARTY_NOTICES.md` 对应段落，再跟随上游 Wails 版本；同步上游改 Wails 版本时必须检查这条 replace 是否仍兼容。

## 17. Windows 桌面默认日志

- `cmd/desktop/desktop_logging.go`（新增）：Windows 桌面默认把日志写到
  `%LOCALAPPDATA%\WeKnora Lite\logs\weknora.log`，并在 `LOG_LEVEL` 未设置时默认 `info`
  （`-H windowsgui` 没有控制台，之前启动即崩看不到日志；默认 debug 会把文档/消息内容预览落盘）；
  同时把标准库 `log` 重定向到同目录的 `webview2.log`（go-webview2 的诊断走 std log）。
  `main.go` 的 `configureDesktopStorage` 里只加一行调用。
- `cmd/desktop/desktop_logging_test.go`（新增）：默认值与显式值保留、std log 落盘；不依赖 Windows 构建标签，跨平台可跑。
