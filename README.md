# darner-dina

> 第三方游戏外启动器（非官方，开源）。Darner（TrustNo1/Darner）的局外中文启动器：只负责发现路径、把 ini 配置可视化、启动游戏；不改 Darner 后端，不打包 `darner.exe`，不含任何游戏文件。
>
> 当前阶段：**M1 纯核心 + M2 界面**。纯核心 `internal/core` 已完成并有 Linux 单元测试；MyGo 原生界面已从 M0 spike 改造成正式界面，接通概览页、画面页与简版帧生成页。

## 功能现状

### 已实现

- **路径发现（纯 Go，`internal/core`）**
  - `folders.txt`（固定 `%LOCALAPPDATA%\darner\folders.txt`）与 `DARNER_HOME` / `DARNER_DATA_DIR` / `DARNER_CACHE_DIR` 优先级；`_PICKED` 标记；`MOVE_HOME_FROM` 迁移失败回退旧 home；`MOVE_CACHE_FROM` 待迁移提示；默认 `data` / `cache-next`。
  - TitleID 读游戏目录 `MicrosoftGame.config` 的 `Game/TitleId`；缺失/为 0/非法时按 Darner 规则回退 `7952987A` 并标记。
  - `settings.ini` / `menu_style.ini` / `dlss5.ini` 定位（`<data>\<TitleID>\` 下）。
  - `controls.ini` 六级搜索顺序（`DARNER_CONTROLS_INI` > exe 上级目录 > 上级目录 `data\7952987A\` > exe 同目录 > cwd > settings.ini 同目录）与 Darner 的默认写入位置（`bin\` 时取父目录，否则 exe 同目录）。
  - 启动器自身配置保存在 `%LOCALAPPDATA%\darner-dina\config.json`（Linux 测试注入 base dir）。
- **ini 保真读写**
  - `settings.ini` 分段保真：保留注释、空行、未知键、顺序；重复键取最后一行；新键插入所属 section 末尾；`renamed_key` 旧键迁移；UTF-16 LE/BE BOM 或 UTF-8 lossy 解码；写回 UTF-8（settings/menu_style/dlss5 统一 LF、无 BOM；`controls.ini` 保留原 EOL 与 UTF-8 BOM，并处理键别名）。
  - 写前备份 `.bak`（原始字节，只留一份）+ 临时文件原子 rename + 写前 mtime/size 乐观锁（冲突返回 `ErrStampChanged`，不覆盖外部修改）。
  - `dlss5.ini` 按 Darner `neural.rs` 语义整文件重写 9 行；`menu_style.ini` 按扁平 key = value 保真写入（F1 自己写回时仍会重排并丢注释，这是 Darner 的行为）。
- **schema 静态子集（52 项）**
  - 数据模型区分文件 / section / 原始 token / 中文显示文案 / 默认值 / `DARNER_*` 环境变量覆盖 / 生效时机；覆盖画面、超分、帧生成、DLSS 5 的 9 项、`console`、`engine`、常用 advanced 与 controls 键。
  - 中文文案复用 Darner `locales/zh-CN.json`（GPL-3.0-or-later）；DLSS 5 文案由 `neural.rs` 翻译。
  - 环境变量覆盖检测：`DARNER_*` 进程环境变量或 `menu_style.ini` 中的 `DARNER_*` 行会锁定对应项（`controls.ini` 按源码行为只有文件优先，环境变量只作默认值，不锁定）。
- **环境检查与启动**
  - 环境检查项：`darner.exe`、游戏文件、`settings.ini` 位置、`nvngx_dlssnr.dll`（`darner.exe` 同目录或 `dlss5-compat\`，严格校验 276,162,560 字节）、`D3D12\D3D12Core.dll`、DLSS 与 FSR 目录；绿/黄/红状态。
  - 裸启动 `darner.exe`（无任何参数，cwd 固定为 exe 所在目录）；预编译使用源码确认的 `darner.exe preload [game_exe]`（单独 `--preload` 是旧的裸启动兼容形式，不是预编译）。
  - 游戏运行检测按完整路径匹配 `darner.exe` 与 `<darner 目录>\native\darner.exe`，排除启动器自身；运行中锁定全部编辑。
  - 不自动运行 `darner config`；不预创建 `settings.ini`（首次改动时才写文件）。
- **界面（MyGo v1.0.0-beta.16，纯 Go 无 cgo、无 WebView，1180×760，216px 侧边栏，黑白灰）**
  - 侧边栏：黑白线条蜻蜓图标（`assets/icon.png`）+ `darner-dina` + 「第三方游戏外启动器」；导航 概览/画面/帧生成/控制/工具与日志/关于；底部两个描边按钮「Darner 仓库」→ `https://git.gtahub.st/TrustNo1/Darner`、「启动器仓库」→ `https://github.com/cycocyco/darner-dina`；状态卡（就绪状态 + darner 版本 + 当前模式，读不到时显示未定位）。
  - 首次运行引导：未定位 `darner.exe` 时概览页显示引导卡；原生打开对话框选 `darner.exe`，自动在 exe 同目录或 `DARNER_GAME_DIR` 找 `game_scarlett_master.exe`，展示 data/cache/settings 路径；darner.exe、游戏目录、data、cache 提供手动选择；选后写入 `%LOCALAPPDATA%\darner-dina\config.json`。
  - 概览页：Native/Classic 分段（写 `menu_style.ini` `engine`）、Series S/X 分段（写精确小写 `console`）、开始游戏大按钮、预编译着色器按钮、环境检查卡、显存推荐预设卡（8/12/16/24GB+，明确标注为启动器建议、非 Darner 官方预设，点击应用对应设置子集并保留 `.bak` 备份）。
  - 画面页：显示 / 超分辨率 / DLSS 5 神经渲染分组；控件与 schema 子集接通写 `settings.ini` 与 `dlss5.ini`；未进过游戏时只读展示默认值、首次改动才创建 `settings.ini`；环境变量固定项显示锁定徽标并禁用；游戏运行中锁定全部编辑；支持「还原本页默认」。
  - 帧生成页：采用**简版共享 schema 子集**（不是占位页），复用画面页的控件渲染器读取/写入帧生成与光线/模型相关键。
  - 控制 / 工具与日志 / 关于：占位页，写明「即将推出」。

### 未完成 / 后续里程碑

- **配置分享 M4**：方案保存/导出/导入/删除/应用、官方导出格式兼容、`darner-dina` 元数据段、差异预览。
- **工具与日志 M5**：预编译日志与取消、清缓存、打包日志、获取 DLSS/FSR、`darner config` 诊断按钮（需先提示副作用）。
- **托盘**：托盘图标与最小化到托盘（当前保持窗口打开并锁定编辑）。
- **exe 图标嵌入**：`assets/icon.ico` 已就绪，但本轮未做 winres/rsrc 嵌入（`-H=windowsgui` 产物未嵌资源图标）。
- **控制页完整实现**（键位绑定、提示图标、震动等）与 **关于页完整内容**。
- 环境检查中的 Resizable BAR 探测、着色器缓存大小、VC++ 运行库、多玩家档案说明等。
- 高级设置项 UI（`internal/core` schema 已包含部分常用 advanced 键，但未在页面展开）。
- 真实 Windows 10/11 实机验证仍需 lee 进行（窗口/中文渲染/原生对话框/进程锁定/启动游戏/托盘等）。

## 构建与检查

```sh
# 本机 Go 1.27.5 安装在 ~/workspace/tools/go
export PATH="$HOME/workspace/tools/go/bin:$PATH"

go mod download

# 单元测试（core + ui.Tester 无窗口测试，Linux 可跑）
go test ./...

# 静态检查与格式（Linux 目标 + Windows 交叉 vet）
gofmt -l .
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...

# 交叉编译 Windows amd64 GUI exe（纯 Go，无 cgo，-H=windowsgui）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -trimpath -tags mygo_noinspector \
  -ldflags "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1" \
  -o build/darner-dina.exe .

# 重新生成 2 倍缩放界面截图（ui.Tester 无窗口渲染）
DARNER_WRITE_SCREENSHOTS=1 go test ./internal/ui -run TestScreenshots -count=1
```

当前产物：

- `build/darner-dina.exe`：**14,115,840 字节（约 13.46 MiB）**，PE32+ x86-64 GUI 可执行文件。
- SHA256：`afbe4d389bb6f3101f2b90b6976a15d4457c7e91d00437dde6602be3f87b6f1a`
- 截图（ui.Tester 无窗口渲染，2 倍缩放 2360×1520）：
  - `build/screenshot-overview.png`
  - `build/screenshot-graphics.png`

## 与 Darner 源码对齐的注意点（PLAN 与源码冲突时以源码为准）

- **预编译参数**：`darner.exe --preload` 单独出现会被 `main.rs starts_bare()` 当成旧的裸启动（直接进游戏），**不是**预编译；预编译命令是 `darner.exe preload [game_exe]`。界面按钮使用后者。
- **`darner config` 不是只读命令**：会触发 `folders::apply()` 的目录复制/缓存移动/改写 `folders.txt`；启动器不自动调用，仅保留未来工具页显式诊断入口。
- **`controls.ini` 位置**：不一定在 `settings.ini` 同目录，按 `mouse.rs` 六级搜索顺序定位；未找到时按 `default_controls_save_path` 决定写入位置。且 `extra.rs fixed()` 对 `Store::Controls` 返回 false——环境变量只是默认值，controls 文件优先，因此 controls 键不标记为环境变量锁定。
- **迁移失败回退**：只有 `MOVE_HOME_FROM` 复制失败会回退旧 home（本次运行沿用旧目录，下次启动重试）；`MOVE_CACHE_FROM` 迁移失败时 Darner 仍使用新缓存目录、保留旧缓存目录，不改变 `cache_dir` 解析结果（本实现同样只给提示）。
- **`nvngx_dlssnr.dll`**：位于 `darner.exe` 同目录或 `dlss5-compat\`（不在游戏目录），且大小必须严格等于 276,162,560 字节。
- **`dlss5.ini`**：位于 `settings.ini` 同目录，值格式独立（Off/On、0–3、0%–100%、Auto）；Darner 每次保存整文件重写 9 行；官方配置导出格式不包含它。
- **`menu_style.ini`**：扁平 `key = value`；F1 下次写回会按字母序重排并丢注释——启动器单方面保真，不承诺 F1 之后仍保真。
- **TitleID**：缺 `MicrosoftGame.config` 时按 `run.rs` 回退硬编码 `7952987A`，不做静默目录扫描。

## 许可证与上游致谢

- **darner-dina 采用 GPL-3.0-or-later**（与 Darner 上游一致），完整许可证见 [`LICENSE`](LICENSE)（GPL-3.0 全文，从 Darner 仓库 `LICENSE` 复制并确认上游 README/License 为 GPL-3.0-or-later）。
- 上游项目：**Darner**（TrustNo1/Darner），仓库 <https://git.gtahub.st/TrustNo1/Darner>，许可证 GPL-3.0-or-later。设置项 key/schema 收集自 `crates/darner-game/src/settings.rs`、`crates/darner-hle/src/settings/extra.rs`、`neural.rs` 等源码；中文界面文案复用了 `locales/zh-CN.json`；对 Darner 作者与贡献者致谢。
- 本项目为**非官方**第三方启动器，与 Darner 作者、游戏开发商/发行商无关；不包含任何游戏文件或 Darner 可执行文件。
- 内置 Inter 字体（SIL Open Font License 1.1）；中文回退系统字体（Windows 优先 Microsoft YaHei UI，Linux 回退 Noto Sans CJK SC）。

## 仓库结构

```
darner-dina/
  main.go                     入口：注册字体、创建窗口、启动进程监控
  assets/
    assets.go                 嵌入 Inter 字体与 icon.png
    icon.png / icon.ico       黑白线条蜻蜓应用图标（exe 图标嵌入待做）
  internal/
    core/                     纯 Go 核心（不依赖 MyGo，Linux 可测）
      env.go                  环境快照与跨平台路径小工具
      paths.go                folders.txt/环境变量/迁移回退/TitleID/controls 搜索
      discover.go             配置 + 环境发现
      inifile.go              ini 保真编解码、原子写、备份、乐观锁
      schema.go / schema_data.go  schema 数据模型与静态子集
      dlss5.go                dlss5.ini 编解码
      workspace.go            三份配置文件的读写与锁/校验/环境变量覆盖
      presets.go              显存推荐预设与还原默认
      envcheck.go             环境检查项
      launch.go               裸启动 / preload / 进程路径检测 / 版本探测
      process_linux.go / process_windows.go / process_other.go
      config.go               %LOCALAPPDATA%\darner-dina\config.json
      testdata/               自己构造的 ini / manifest 测试夹具
    ui/
      app.go / overview.go / graphics.go / framegen.go / placeholders.go
      settings_ui.go          设置行与控件绑定
      widgets.go / theme.go   黑白灰主题与自绘控件
      app_test.go             无窗口 UI 测试 + 截图生成
  tools/                      （后续）schema 生成 / 字体子集脚本
  build/                      构建产物（.gitignore 忽略）
  go.mod / go.sum             锁定 MyGo v1.0.0-beta.16
```

## 开发笔记（MyGo 踩坑，M0/M2 记录）

- `ui.Segmented(...)` 链式 `.Style()` 会丢掉 `.Choice(i)`，需先保存 `ChoiceElement` 再调 `.Choice`。
- 样式状态不能嵌套：`s.Checked(s.Hover(...))` 运行时 panic。
- 内置 `ui.Switch` 的开启轨道固定用主题 `Accent` 且滑块恒为白色；「白轨黑钮」需用 `ui.SwitchBase` + 自定义 `Draw` + `ui.Effect` 重绘。
- `mygo.Dialog.Open/Save` 阻塞当前 goroutine；在 `OnClick` 主线程里要放进 goroutine，并用 `win.Update` 回写。
- 裸 `go build` 交叉编译产物默认 console 子系统；桌面应用必须加 `-ldflags "-H=windowsgui"`。
- 同一标签文本同时出现在行标题和控件 `Label` 上时，`ui.Tester.Focus` 会先找到不可聚焦的文本元素；滑杆 Label 加了「滑杆」后缀以区分。
- `ui.Tester` 可无窗口验证布局、配色、交互、滚动、环境变量锁定和 IME 状态，但不能替代 Windows 下真实 DirectWrite / IMM32 / 对话框 / D3D11 表现。
