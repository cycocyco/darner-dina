# darner-dina

> **项目已停止维护。** Darner 新版本已内嵌官方启动器，本项目不再更新，也不再适配后续 Darner 版本。现有版本与历史发布保留供参考；新用户请使用 Darner 官方启动器。感谢所有使用、反馈和参与过这个项目的人。

> 第三方游戏外启动器（非官方，开源）。Darner（TrustNo1/Darner）的局外中文启动器：只负责发现路径、把 ini 配置可视化、启动游戏；不改 Darner 后端，不打包 `darner.exe`，不含任何游戏文件。
>
> 当前阶段：**M1 纯核心 + M2 界面 + M4 配置分享 / 模组页 / 快捷键速查 / 运行时页 + 工具与日志 / 控制 / 关于页 + 独立目录整理 + 存档管理（导出 zip / 导入 / 多档案） + 自绘无边框标题栏 + exe 图标嵌入**。纯核心 `internal/core`、`internal/profile` 与 `internal/saves` 均带 Linux 单元测试；MyGo 原生界面接通概览、画面、帧生成、控制、模组、运行时、工具与日志、关于与配置分享，支持工具子命令流式日志、独立目录整理、存档管理与迁移、设置搜索与运行时组件检测/下载/归置。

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
- **schema 静态子集（262 项：181 项常用 + 81 项专家）**
  - 数据模型区分文件 / section / 原始 token / 中文显示文案 / 默认值 / `DARNER_*` 环境变量覆盖 / 生效时机；覆盖画面、超分（含 Native 新增的 `rr_raw` 原始反射）、帧生成、DLSS 5 的 9 项、`console`、`engine`、常用 advanced、Native 48 项、第二轮补入的 menu_style STARTS（含 `dlc_owned` 已拥有的主机追加内容等）与 controls 键。
  - 专家设置：Darner `Page::Untested` 的 81 项 `settings.ini` 键（写入 `[untested]` 段，`Group=expert`）已加入 schema；每项 About 注明「Darner 作者未逐项验证，实际效果未知，请谨慎调整。」。
  - 中文文案复用 Darner `locales/zh-CN.json`（GPL-3.0-or-later）；DLSS 5 文案由 `neural.rs` 翻译。
  - 环境变量覆盖检测：`DARNER_*` 进程环境变量或 `menu_style.ini` 中的 `DARNER_*` 行会锁定对应项（`controls.ini` 按源码行为只有文件优先，环境变量只作默认值，不锁定）。
- **环境检查与启动**
  - 环境检查项：`darner.exe`、游戏文件、`settings.ini` 位置、`nvngx_dlssnr.dll`（`darner.exe` 同目录或 `dlss5-compat\`，严格校验 276,162,560 字节）、`D3D12\D3D12Core.dll`、DLSS 与 FSR 目录；绿/黄/红状态。概览页路径区与首次引导逐项显示路径状态点：Darner 本体、游戏目录、数据目录、缓存目录、设置文件已定位为绿灯、未定位为红灯（沿用现有状态点配色）。
  - 裸启动 `darner.exe`（无任何参数，cwd 固定为 exe 所在目录）；预编译使用源码确认的 `darner.exe preload [game_exe]`（单独 `--preload` 是旧的裸启动兼容形式，不是预编译）。
  - 游戏运行检测按完整路径匹配 `darner.exe` 与 `<darner 目录>\native\darner.exe`，排除启动器自身；运行中锁定全部编辑。
  - 不自动运行 `darner config`；不预创建 `settings.ini`（首次改动时才写文件）。
- **模组管理（`internal/core` + 界面）**
  - 搜索顺序按 Darner 源码：`DARNER_MODS_DIR` > exe 上级 `mods` > exe 同级 `mods` > `%LOCALAPPDATA%\darner\mods`（以及 `native\` 布局补全）；`ModsDir` 返回当前生效目录并自动创建。
  - 列出 `.dll` / `.asi` 与 `.disabled` 禁用文件，计算大小、目录、同名遮蔽（先到者生效）、`vicehook.dll` 宿主与 `winmm.dll` 代理标注；`SetModEnabled` 通过 `.disabled` 后缀启停并防重名冲突；`ImportMods` 复制文件且同名不覆盖。
  - `DeleteModToRecycleBin` 在 Windows 使用 `shell32!SHFileOperationW` + `FOF_ALLOWUNDO` 移入回收站（纯 Go syscall，无 cgo），非 Windows 返回明确错误。
  - 全部禁用总开关保存在启动器配置 `config.json` 的 `disable_all_mods` 字段（UI 层合并写入，不改 `core.LauncherConfig` 结构）；开启后启动游戏注入 `DARNER_NO_MODS=1`（裸启动参数与 cwd 语义不变）。
- **上次启动模式与版本提示（`internal/core`）**
  - `LastLaunchMode` 定位最新 Darner 游玩日志，判断实际 Native 或回退 Classic 及原因（ReBAR、游戏文件校验、仅 Classic 选项、设置选择 Classic 等）；找不到日志返回 `ok=false`。
  - `VersionNotes` 版本知识表（如 `v2026.12.24.04` 建议关闭原始反射改用光线重建；未知版本返回空）。
- **配置分享（M4，`internal/profile` + UI 方案库）**
  - 方案文件采用 `internal/profile` 分层格式：Darner 官方导出格式（`[darner-settings]` + `[settings]`/`[menu]`/`[controls]`/`[controller]`）+ `[darner-dina]` 元数据 + `[darner-dina-dlss5]`（DLSS 5 的 9 项）；方案库文件用稳定 ID 命名存于 `<启动器配置目录>/profiles/`（`local-*` 本地、`imported-*` 导入），显示名存元数据。
  - 保存当前为方案（命名弹窗、重名校验与覆盖确认）；方案列表（内置预设 + 本地/导入，仅显示名称、显存（如有）与备注，不展示作者/来源/时间等冗余标签）。
  - 应用（先显示差异预览，应用前自动备份到 `profiles/.pre-apply/` 并只保留最近 5 份；环境变量固定项跳过；不含 DLSS 5 段时保持 `dlss5.ini` 不变）；导出（原生保存对话框，默认文件名 `darner-settings-export.ini`；页面与结果消息明示 F1 导入不含 DLSS 5 段、忽略元数据段的丢失范围）；导入（原生打开对话框，校验格式头/版本，复刻 F1 的注释剥离、`renamed_key`、环境变量固定跳过、机器相关/路径值跳过、未知键忽略、`[controller]` 绑定校验；差异预览后可选仅保存或保存并应用）；删除方案（二次确认，内置只读）。
- **运行时检测与安装（`internal/core` + 界面）**
  - `ListRuntimes` 检测五项组件并给出名称、说明、安装状态、版本、路径、大小与下载能力：NVIDIA Streamline/DLSS（`nvidia-sdk\Streamline\bin\x64`）、AMD FidelityFX FSR（`amd-fidelityfx`）、DLSS 5 神经渲染（`nvngx_dlssnr.dll`，严格校验 276,162,560 字节）、Intel XeSS 帧生成（`xess\`）、Agility SDK（`D3D12\D3D12Core.dll`，仅检测）。
  - `DownloadRuntime` 使用 `net/http` 下载并回报字节进度：NVIDIA Streamline v2.14.16 与 Intel XeSS v3.0.2 走 zip（SHA-256 校验、仅提取清单内条目、防 zip slip），AMD FidelityFX v2.4.0 逐文件校验 SHA-256；先暂存、校验通过后原子替换，失败清理临时文件且不破坏既有安装；DLSS 5 与 Agility SDK 不提供下载，只给出放置位置与说明。
  - `ReuseRuntime` 支持「复用」已有运行时：自动识别所选源文件夹中的运行时文件并复制到 Darner 本体 exe 同级、校验目标文件；支持 NVIDIA Streamline / AMD FidelityFX FSR / DLSS 5 / Intel XeSS，Agility SDK 仅检测不支持复用。
  - 运行时页：列表展示名称、说明、状态（已安装绿点/未安装黄点）、版本/路径/大小；未安装且可下载项提供主按钮「下载」并在下载中显示进度条与百分比（progress 回调经 `win.Update` 回写信号），完成后刷新列表，失败显示错误并可重试；每个可复用项（NVIDIA Streamline / AMD FidelityFX FSR / DLSS 5 / Intel XeSS，含已安装项）旁提供次要按钮「复用」，与下载按钮并列，点击弹出原生文件夹选择框（标题说明选择已有运行时所在文件夹），后台 goroutine 调用 `core.ReuseRuntime(paths, id, srcDir)` 拷贝并经 `win.Update` 回写，完成后刷新列表状态，失败在对应行内显示「复用失败：…」；已安装项不重复显示下载按钮，复用可覆盖已安装文件（保持克制，不额外增加更新按钮）；DLSS 5 虽不可下载但支持复用，Agility SDK 仅检测且不可复用；不可下载项保留「打开目标目录」；游戏运行中锁定下载与复用。
  - 运行时页页头标题旁只放一个问号图标（不在各按钮旁重复），悬停用 MyGo 原生 `Tooltip` 显示提示框，文案：「复用是把已有运行时文件复制一份到 Darner 本体目录，各启动器单独管理，互不影响。」（MyGo v1.0.0-beta.16 自带 Tooltip，未自绘浮层）。
- **界面（MyGo v1.0.0-beta.16，纯 Go 无 cgo、无 WebView，1180×760，216px 侧边栏，黑白灰）**
  - 自绘无边框标题栏：窗口采用 `Frameless + Transparent + CornerRadius 14`（MyGo 在 Windows 10/Linux 上由原生 UI 裁切透明帧圆角，Windows 11 使用系统圆角；最大化时 `CornerRadius()` 为 0、裁切取消）；顶部整栏可拖拽，双击标题栏最大化/还原；右上角自绘最小化/最大化-还原/关闭三按钮（细线条图标、悬停背景，最大化按钮带 `MaximizeButton` 以保留 Windows 11 贴靠布局；关闭按钮悬停为红底白字，是标题栏中唯一的功能色例外）；窗口边缘缩放由 MyGo 的无边框窗口边缘命中区保留。
  - 侧边栏：黑白线条蜻蜓图标（`assets/icon.png`）+ `darner-dina` + 「第三方游戏外启动器」位于标题栏左侧；导航共 8 项：概览/画面/帧生成/控制/**模组**/**运行时**/工具与日志/关于；底部两个描边按钮「Darner 仓库」→ `https://git.gtahub.st/TrustNo1/Darner`、「启动器仓库」→ `https://github.com/cycocyco/darner-dina`；状态卡（就绪状态 + darner 版本 + 当前模式 + 上次启动实际模式/回退原因 + 版本提示，读不到时显示未定位/尚无记录）。
  - 首次运行引导：未定位 Darner 本体时概览页显示引导卡；原生打开对话框标题为「选择 Darner 本体（.exe）」，过滤器仍为 `*.exe`，接受带版本号文件名（如 `darner-v2026.12.24.04.exe`），错误提示不再要求改名；自动在 exe 同目录或 `DARNER_GAME_DIR` 找 `game_scarlett_master.exe`，展示 data/cache/settings 路径；Darner 本体、游戏目录、data、cache 提供手动选择并在每项旁显示绿/红状态点；选后写入 `%LOCALAPPDATA%\darner-dina\config.json`。
  - 概览页：右上「配置分享」入口打开方案库；Native/Classic 分段（写 `menu_style.ini` `engine`）、Series S/X 分段（写精确小写 `console`）、开始游戏大按钮、预编译着色器按钮、若 schema 存在额外 `PageOverview` 项则按分组渲染在英雄卡下方（复用设置行控件，支持默认值、环境变量锁定与写入）、环境检查卡（含路径状态点）、显存推荐预设卡（8/12/16/24GB+，明确标注为启动器建议、非 Darner 官方预设，点击应用对应设置子集并保留 `.bak` 备份）、启动状态与版本提示卡（`LastLaunchMode` 与 `VersionNotes`）。
  - 画面页：显示（含分辨率与无边框全屏相邻）/ 超分辨率（`rr_raw` 紧跟在「光线重建 (DLSS)」下方）/ DLSS 5 神经渲染 / 质量与世界 / 显示（高级）/ 专家设置 / 通用与启动（含 `dlc_owned` 已拥有的主机追加内容、画质预设等）/ 管线与缓存 / 性能面板与 HUD / 内存与预算 / 成就与暂停菜单 / F1 菜单与界面 / 高级选项分组，纳入 schema 中原本只在 `PageAdvanced` 的 display/quality/general/layer 项（纹理质量、行人/交通密度、绘制距离、无边框全屏、HDR、ReBAR、Reverse ReBAR、曝光、Gamma、垂直同步间隔、Supersampling、界面语言、管线缓存等）；分组按 schema 去重，所有画面与 advanced 键（当前 191 项，含 81 项专家）均只出现一次；未识别的 schema 分组也会生成带标题的卡片而不是静默隐藏；控件接通写 `settings.ini`、`menu_style.ini` 与 `dlss5.ini`；未进过游戏时只读展示默认值、首次改动才创建 `settings.ini`；环境变量固定项显示锁定徽标并禁用；游戏运行中锁定全部编辑；支持「还原本页默认」；搜索框覆盖新增分组与全部新键。
    - 专家设置（`Group=expert` 的 81 项）单独收进「专家设置」折叠分组：默认收起，标题旁注明「以下项目自动收集自 Darner 源码，作者未逐项验证，改动风险自担。」与项数；点击标题展开/收起；81 项只在展开时才构建与渲染行控件（默认收起不进入布局树）；搜索命中专家项时自动展开并显示「匹配 N / 81 项」与「已自动展开」，清空搜索后恢复默认收起；专家项同样接通写 `settings.ini` 的 `[untested]` 段。
  - 帧生成页：采用**简版共享 schema 子集**（不是占位页），复用画面页的控件渲染器读取/写入帧生成与光线/模型相关键，并检查覆盖 `PageFrameGen` 全部 schema 键（当前 26 项：帧生成 / 光线与模型 / 专家设置，剩余键按 schema 分组自动成卡防遗漏）；与画面页顶部均带搜索框，按标签、说明或键名实时过滤设置项（支持多关键词，无匹配时给出提示）；若核心给 `PageFrameGen` 添加 `Group=expert` 项，同样以默认收起的折叠分组展示并在搜索命中时自动展开。
  - 模组页：列表（文件名/大小/目录/启用开关/遮蔽警告/ViceHook 宿主与 winmm 代理标注）、导入（原生多选对话框）、删除（确认后进回收站）、全部禁用总开关、一键打开 mods 目录；游戏运行中锁定全部模组操作。删除在非 Windows 会显示核心返回的明确错误。
  - 配置分享页（概览入口）：F1 兼容与导出范围说明卡、保存当前为方案（命名弹窗）、导入方案、方案库列表（内置预设 + 本地/导入，仅显示名称、显存与备注）、每行应用/导出/删除；应用与导入均有差异预览弹窗；页面文案保持专业克制。
  - 工具与日志页：
    - Darner 工具：预编译着色器（`darner.exe preload`，流式输出区实时显示 stdout/stderr，可取消并结束 preload 进程树）、清理着色器缓存（`darner.exe clear-shaders`，二次确认弹窗）、打包日志（`darner.exe zip-logs`，完成后自动打开日志目录）、NVIDIA 着色器堆只读状态检查（`darner.exe nv-profile`，不安装/不移除驱动配置）。游戏运行中锁定全部工具执行。
    - 打开文件夹按钮组：Darner 目录 / 游戏目录 / data / cache / 日志 / 模组，调用 `core.OpenFolder`；目录未定位时禁用并显示原因。
    - 最新日志：在页内显示最新游玩日志尾部（最多 200 行，读取文件末尾最多 64 KiB，不调用外部编辑器）；无日志时给出提示。
    - 存档管理（工具页，位于存档迁移之前）：按 Darner 源码布局读取 `<data>\<TitleID>\profiles.txt`（由 `settings.ini` 所在目录推导 TitleID 目录；无列表时仅主档案），多档案时提供下拉选择并默认主档案 `main`；主档案 saves/storage 位于 `<data>\<TitleID>\`，其他档案位于 `profiles\<id>\`。展示当前档案的存档路径、文件数、大小与最新修改时间（`saves.Info`）。导出 zip：原生保存对话框，默认文件名 `darner-saves-<YYYYMMDD>.zip`，默认只导出 `saves` 并明示，可勾选「包含 storage」（默认关闭）一并导出 `storage`；导入：提供「导入 zip…」与「导入文件夹…」两个入口（`saves.Import` 自动识别 zip、saves 文件夹或含 saves/ 的上级文件夹，源含 storage 时一并恢复），二次确认弹窗说明导入前会将现有存档备份为 `saves.bak-<时间戳>`（storage 同理），完成后反馈导入文件数/大小与备份位置；游戏运行中锁定导入（导出仍可用）。
    - 存档迁移（位于工具页，与清缓存/打包日志同属文件维护操作且同样受运行锁定）：接 `internal/saves.Migrate`，选择源/目标 saves 文件夹（目标默认为当前 Darner `<data>/<TitleID>/saves`）；目标非空时先改名 `<目标>.bak-<时间戳>` 备份再复制，源目录不动；界面明示仅迁移 `saves`、不复制 `settings.ini`/`temp`/`storage`，并反馈复制文件数、字节数与备份路径。
    - 独立目录整理（工具页，位于存档迁移之后）：把 Darner 本体、data 与 cache 从游戏目录与 C 盘归整到独立目录，之后启动自动指向该目录。卡片说明用途并显示当前状态（`paths.IndependentDir` 非空时显示「已在独立目录」及当前目录；否则按路径是否位于游戏目录/C 盘显示「已在独立目录」/「需要整理」/「未定位」，并展示当前 Darner/data/cache 路径）；点击「选择目标目录…」后调用 `core.ScanMove(paths, targetDir)`，在页内展开扫描清单（每项 Kind、来源 → 目标、文件数、大小，以及总大小与红字 `Warnings`）；点击「确认移动…」弹出二次确认，说明移动过程会写入回退日志（`darner-dina-move.log`）并可用于手动回退；确认后调用 `core.ExecuteMove(paths, plan, progress)`，显示进度条、百分比、当前文件与已完成/总字节；完成后由 UI 把 `config.json` 的 `independent_dir` 设为 `plan.TargetDir` 并保存、调用 `reload()` 刷新路径状态（独立目录模式下 `LaunchEnv` 自动注入 `DARNER_*` 指向该目录），并提示之前运行过 `darner.exe nv-profile` 时可能需要管理员身份重新设置；游戏运行中锁定选择目录、扫描与移动。
    - 快捷键速查分区保留在页内（内容源自 `SHORTCUTS.md`，已内嵌进 `internal/ui/shortcuts.go` 以免运行时依赖开发路径；覆盖 F1/F3/F10、人物 mod 切换、Ins 热重载与说明）。
  - 控制页：接通 `controls.ini` 已有 schema 项与第二轮补入的扳机强度/震动/徒手左键等 `controls` 项（当前 20 项，保持「控制方案与鼠标」卡），以及 menu_style 的输入模式/按键提示/DualSense/鼠标键盘等 `input` 组项（当前 23 项，渲染为「手柄与输入」卡）与 `controls.ini` 路径/定位状态；顶部带搜索框，按标签、说明或键名过滤；逐键绑定未纳入 schema，页面明示只做方案切换与说明、不写未知键，并引导在游戏内 F1 菜单编辑；页内提供快捷键速查入口跳转到工具与日志页。
  - 关于页：应用版本（与 `mygo.json` 同步）、Darner 版本、项目说明、双仓库链接按钮、GPL-3.0-or-later 许可证说明、非官方声明、分发范围与 Darner 上游致谢；文案保持严肃专业。
  - exe 图标嵌入：`assets/icon.ico` 通过纯 Go `github.com/akavel/rsrc` 生成并提交 `rsrc_windows_amd64.syso`（不引入 cgo）；交叉编译产物含 RT_GROUP_ICON / RT_ICON 资源。

### 未完成 / 后续里程碑

- **M5 余项**：`darner config` 诊断按钮（需先提示副作用）；工具输出的更细粒度进度解析。
- **托盘**：托盘图标与最小化到托盘（当前保持窗口打开并锁定编辑）。
- **控制页完整键位编辑**：逐键绑定/提示图标/震动等仍由游戏内 F1 菜单承接，启动器 schema 未覆盖前不硬编未知键。
- 环境检查中的 Resizable BAR 探测、着色器缓存大小、VC++ 运行库、多玩家档案说明等。
- 方案分享的范围限制（按 PLAN §14.3/§14.5）：方案只承载启动器 schema 子集 + DLSS 5 九项 + `[controller]` 绑定，不承载未知键、`[layer]` 原始行、`DARNER_*` 行或原始文件快照；F1 导入不包含 DLSS 5 / 元数据段已在界面明示；导出与 F1 的实际互通仍待 Windows 实机验收。
- 真实 Windows 10/11 实机验证仍需在实机进行（无边框窗口圆角/最大化/边缘缩放/贴靠布局、中文渲染、原生对话框、进程锁定、启动游戏、托盘等）。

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

# 重新生成 Windows exe 图标资源（纯 Go，无 cgo；仓库已提交 rsrc_windows_amd64.syso，
# 仅在 assets/icon.ico 更新后需要执行；go build 会自动把该 .syso 链接进产物）
go run github.com/akavel/rsrc@v0.10.2 -ico assets/icon.ico -arch amd64 -o rsrc_windows_amd64.syso

# 交叉编译 Windows amd64 GUI exe（纯 Go，无 cgo，-H=windowsgui）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build \
  -trimpath -tags mygo_noinspector \
  -ldflags "-s -w -H=windowsgui -X github.com/egoist/mygo.production=1" \
  -o build/darner-dina.exe .

# 重新生成 2 倍缩放界面截图（ui.Tester 无窗口渲染）
DARNER_WRITE_SCREENSHOTS=1 go test ./internal/ui -run TestScreenshots -count=1
```

当前产物：

- `build/darner-dina.exe`：**18,473,472 字节（约 17.62 MiB）**，PE32+ x86-64 GUI 可执行文件，`.rsrc` 节含 1 个 RT_GROUP_ICON 与 9 个 RT_ICON（对应 `assets/icon.ico` 的 9 个尺寸）。
- SHA256：`9587397352a0c6a18b7da8a5babd9bbedf2e37e4cb0cc60d1e764aedb6f06169`
- 截图（ui.Tester 无窗口渲染，2 倍缩放 2360×1520）：
  - `build/screenshot-overview.png`
  - `build/screenshot-runtime.png`
  - `build/screenshot-graphics.png`（超分辨率分组：光线重建 (DLSS) 与原始反射 (Beer RR) 可见，原始反射为开启状态）
  - `build/screenshot-framegen.png`（帧生成页：帧生成与光线与模型分组）
  - `build/screenshot-tools.png`
  - `build/screenshot-controls.png`
  - `build/screenshot-about.png`
  - `build/screenshot-mods.png`
  - `build/screenshot-profiles.png`

## 发布与自动更新

自 v0.2.0 起，`mygo.json` 配置了 MyGo 自带的有签名自动更新：

```json
{
  "version": "0.2.0",
  "updates": {
    "publicKey": "KQXgNW2QyQIw5lpIHNRzXdrIZUtYu4q+wRLOBObW6sc=",
    "github": "cycocyco/darner-dina"
  }
}
```

- **签名密钥**：公钥已写入 `mygo.json`；私钥 `mygo-update.key` 不入仓，由维护者离线保管。安装后的客户端只接受用该私钥签名的更新包。
- **需在 GitHub 仓库配置 secret**：在 `cycocyco/darner-dina` 的 Settings → Secrets and variables → Actions 新增 `MYGO_UPDATE_KEY`，值为 `mygo-update.key` 全文（`gh secret set MYGO_UPDATE_KEY < path/to/mygo-update.key`）。`mygo build` 读取的环境变量名是 `MYGO_UPDATER_PRIVATE_KEY`，workflow 已把 `secrets.MYGO_UPDATE_KEY` 映射到该变量；未配置时 release job 会在构建前明确失败。
- **CI 发布**：推送 `v*` tag（且 `mygo.json` 的 `version` 必须等于去掉 `v` 的 tag，如 `v0.2.0` ↔ `0.2.0`）触发 `.github/workflows/release.yml`：创建 draft release → 在 `ubuntu-latest` 安装 Go、NSIS 与 mygo CLI → `mygo build -platform windows/amd64 -upload` 上传 → 全部成功后把 release 发布为 latest（tag 带 `-` 的预发布版标记为 prerelease，不设为 latest）。需要人工审阅 draft 时可移除或跳过 `publish` job。
- **交叉构建可行性**：MyGo 桌面端无 cgo，Linux 上可直接交叉构建 `windows/amd64`；NSIS 只在生成 Windows 安装器时用到（Linux 需安装 `nsis`，否则 `mygo build` 会警告并跳过安装器；workflow 已 `apt-get install -y nsis`）。
- **构建产物**（`build/windows-amd64/`）：
  - `darner-dina.exe`：单文件 Windows GUI exe（更新时替换的目标之一）
  - `darner-dina-0.2.0-windows-amd64.tar.gz`：带签名信息的更新包
  - `update-windows-amd64.json`：更新 manifest（版本、说明、日期、包 URL/大小/`signature`/`signature2`）
  - 安装 NSIS 时另有 `darner-dina-setup-0.2.0-amd64.exe` 与 `install.ps1`
  - 本地带私钥验证构建：

    ```sh
    export PATH="$HOME/workspace/tools/go/bin:$PATH"
    export MYGO_UPDATER_PRIVATE_KEY="$(cat ~/.config/mygo/update-keys/mygo-update.key)"
    ~/workspace/tools/bin/mygo build -platform windows/amd64
    ```

  无更新私钥时非 Linux 平台只编译 exe，不写更新包与 manifest（提示 `Not signing an update`）。
- **更新检查契约（`internal/core`）**：
  - `core.DetectProxies() []string`：先读 `HTTPS_PROXY` / `HTTP_PROXY` / `ALL_PROXY`（及小写写法，值无 scheme 时按 `http://`）；都没有时并发探测本机 `7890, 7897, 10809, 10808, 1080, 20171, 33210, 2080`（TCP 连接超时 300ms）。返回可用代理 URL 列表：每个可达端口同时给出 `http://` 与 `socks5://`，所有 `http://` 排在 `socks5://` 之前（优先 http）。
  - `core.ProxyHTTPClient(timeout) *http.Client`：使用上述代理列表的更新用 HTTP 客户端，连接失败时按列表顺序回退下一个代理；无可用代理则直连。
  - `core.CheckUpdate(ctx) (UpdateInfo, bool)`：读取 `https://github.com/cycocyco/darner-dina/releases/latest/download/update-<GOOS>-<GOARCH>.json`，与当前版本（`core.LauncherVersion`，与 `mygo.json` 同步为 `0.2.0`）比较；总超时 8 秒（含代理探测与下载），失败/超时/HTTP 错误/非法 manifest 一律静默返回无更新且不重试；返回 `UpdateInfo{Version, Notes, Date, URL}` 与 `true`。manifest 必须带 `signature2`（与 Updater 要求一致），真正下载更新包时的 Ed25519 验签由 MyGo Updater 完成。
  - `core.ProxyUpdateSource`：结构性实现 `mygo.UpdateSource`（`Manifest(ctx, prereleases)` / `Open(ctx, url)`），供 `mygo.Updater.SetSource` 使用，使 MyGo Updater 通过代理拉取 manifest 与更新文件而仍由 Updater 做签名校验：`mygo.Updater.SetSource(core.NewProxyUpdateSource(core.ProxyHTTPClient(core.UpdateCheckTimeout)))`。MyGo 另有 `plugins/updater.SetHTTPClient`，但核心层保持不依赖 MyGo，故采用 `SetSource` 方案。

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
  rsrc_windows_amd64.syso     Windows 图标资源（由 assets/icon.ico 经 akavel/rsrc 生成并提交）
  assets/
    assets.go                 嵌入 Inter 字体与 icon.png
    icon.png / icon.ico       黑白线条蜻蜓应用图标（icon.ico 嵌入 exe 资源）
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
      mods.go / mods_windows.go / mods_other.go  模组搜索、列目录、启停、导入、回收站删除
      logdetect.go            上次启动实际模式/回退原因日志解析
      runtime.go              运行时检测、下载校验与安全归置
      tools.go                darner 工具子命令（preload/clear-shaders/zip-logs/nv-profile）、OpenFolder、LogDir、LatestLog
      versionnotes.go         版本知识表（原始反射等提示）
      process_linux.go / process_windows.go / process_other.go
      config.go               %LOCALAPPDATA%\darner-dina\config.json
      testdata/               自己构造的 ini / manifest 测试夹具
    profile/                  方案格式包：Parse/Serialize/Metadata + 内置预设
    ui/
      app.go / overview.go / graphics.go / framegen.go / placeholders.go
      controls.go             控制页（controls.ini schema 项、位置说明、键位绑定说明、快捷键入口）
      about.go                关于页（版本、项目说明、双仓库、许可证、非官方声明与致谢）
      tools.go                工具与日志页（流式工具输出/取消、清缓存确认、打包日志、打开目录、最新日志尾部）
      move.go                 独立目录整理（当前状态判断、目标目录选择、扫描清单展开、二次确认、移动进度与完成刷新）
      saves_ui.go             存档管理（profiles.txt 解析、当前档案选择、存档统计、导出 zip、导入确认/备份反馈、运行锁定）
      search.go               画面/帧生成页设置搜索框与过滤
      mods.go                 模组页（列表/导入/开关/删除确认/总开关/打开目录/运行锁定）
      profiles.go / profiles_store.go  配置分享页与方案库（快照/差异/应用/备份/导出/导入/删除）
      titlebar.go             自绘无边框标题栏与窗口控制按钮
      runtime.go              运行时页（检测列表、下载进度、复用、失败重试、打开目标目录、运行锁定、页头原生 Tooltip 说明）
      shortcuts.go            快捷键速查卡片内容与渲染
      launch_env.go           带 DARNER_NO_MODS=1 的裸启动
      uistate.go              config.json 中 UI 字段合并、原子写
      settings_ui.go          设置行与控件绑定
      widgets.go / theme.go   黑白灰主题与自绘控件
      app_test.go             无窗口 UI 测试 + 截图生成
      mods_ui_test.go / runtime_ui_test.go / titlebar_ui_test.go / profiles_ui_test.go / profiles_store_test.go  新功能测试
      tools_ui_test.go / saves_ui_test.go / pages_ui_test.go  工具/存档管理/存档迁移/控制/关于/搜索界面测试
      move_ui_test.go         独立目录整理状态判断、扫描/移动流程、进度、错误与运行锁定测试
  tools/                      （后续）schema 生成 / 字体子集脚本
  build/                      构建产物（.gitignore 忽略）
  go.mod / go.sum             锁定 MyGo v1.0.0-beta.16
  mygo.json                   应用版本与自动更新配置
```

## 开发笔记（MyGo 踩坑，M0/M2 记录）

- `ui.Segmented(...)` 链式 `.Style()` 会丢掉 `.Choice(i)`，需先保存 `ChoiceElement` 再调 `.Choice`。
- 样式状态不能嵌套：`s.Checked(s.Hover(...))` 运行时 panic。
- 内置 `ui.Switch` 的开启轨道固定用主题 `Accent` 且滑块恒为白色；「白轨黑钮」需用 `ui.SwitchBase` + 自定义 `Draw` + `ui.Effect` 重绘。
- `mygo.Dialog.Open/Save` 阻塞当前 goroutine；在 `OnClick` 主线程里要放进 goroutine，并用 `win.Update` 回写。
- 裸 `go build` 交叉编译产物默认 console 子系统；桌面应用必须加 `-ldflags "-H=windowsgui"`。
- 同一标签文本同时出现在行标题和控件 `Label` 上时，`ui.Tester.Focus` 会先找到不可聚焦的文本元素；滑杆 Label 加了「滑杆」后缀以区分。
- `mygo.FileFilter` / `mygo.OpenDialogOptions` / `mygo.SaveDialogOptions` 在 `mygo` 包（不是 `ui` 子包）；`ui.TextInput` 的 `MaxLength`/`OnSubmit` 需在 `.Style()`/`.Label()` 之前调用（链式返回类型会退化为 `ui.Element`）。
- 多行操作按钮用独立 `Label`（如「应用 方案名」）区分 `ui.Tester.Click`，界面显示文本仍可重复。
- 对话框 `ui.Dialog` 的构建函数在每次打开时运行，适合读取待处理状态；`AlertDialog` 的 title 是字符串、message 可传 `func() string` 以反映打开时的状态。
- 自绘标题栏使用 `Frameless: true` + `Transparent: true` + `CornerRadius: 14`：MyGo beta.16 在 Windows 10 上用原生 UI 裁切透明帧圆角，Windows 11 用 DWM 系统圆角；最大化时 `CornerRadius()` 返回 0 且裁切自动取消。`DragWindow` 已内置拖拽与双击最大化/还原，最大化按钮需加 `.MaximizeButton()` 才会在 Windows 11 悬停时显示贴靠布局；`frameless` 窗口的顶部/侧边缩放命中区由 MyGo 的透明命中窗口提供。
- 运行时下载在 goroutine 中调用 `core.DownloadRuntime`，progress 回调必须经 `win.Update` 回写进度信号；`ui.Tester` 无窗口时走同步路径，便于单元测试覆盖进度与失败重试。
- 运行时复用使用 `core.ReuseRuntime(paths, id, srcDir)`：点击「复用」先用 `pickDir` 弹原生文件夹选择框（标题说明选择已有运行时所在文件夹），选好后在 goroutine 中拷贝并经 `win.Update` 回写状态、调用 `ListRuntimes` 刷新；测试无窗口时同步执行。复用说明使用 MyGo v1.0.0-beta.16 原生 `Element.Tooltip`（悬停 0.6s 显示、`RoleTooltip` 无障碍描述），不需要自绘 hover 浮层；全页只在标题旁放一个问号图标。
- 工具子命令（preload / clear-shaders / zip-logs / nv-profile）通过 `core.RunDarnerToolContext` 流式回调输出；回调与完成状态必须经 `win.Update` 回写界面信号，`ui.Tester` 无窗口时同步执行便于测试流式日志、取消与确认弹窗。存档迁移默认目标由 `settings.ini` 所在目录推导（`paths.TitleDir` 是游戏目录而非 data 目录）。
- 独立目录整理通过 `core.ScanMove` / `core.ExecuteMove` 契约接入（UI 用 `Options.ScanMove` / `Options.ExecuteMove` 钩子便于测试）；执行进度经 `win.Update` 回写信号，无窗口测试同步执行。核心 `ExecuteMove` 负责复制/校验/失败回滚并写入 `<目标目录>\darner-dina-move.log`；完成后由 UI 把 `config.json` 的 `independent_dir` 设为 `plan.TargetDir`（同时保留 `disable_all_mods` 等 UI 字段）并保存，再 `reload()` 刷新路径状态；独立目录模式下 `core.DiscoverPaths` 与 `core.LaunchEnv` 自动指向该目录。当前状态优先以 `paths.IndependentDir` 为准，未启用独立目录模式时按路径是否位于游戏目录/C 盘给出整理提示。
- 存档布局：`core.Paths` 没有多档案字段，TitleID 数据目录由 `paths.SettingsFile` 所在目录推导（`TitleDir` 实为游戏目录）；`profiles.txt` 每行 `id<TAB>colour<TAB>name`，主档案固定为 `main` 且其 saves/storage 就在 TitleID 目录下，其他档案为 `profiles/<id>/saves`、`profiles/<id>/storage`；无列表或列表无 `main` 时默认主档案。存档管理卡片与原有存档迁移卡片分开保留，互不冲突；导入入口在游戏运行中禁用并拒绝执行。
- Windows 图标由仓库根目录的 `rsrc_windows_amd64.syso` 提供，Go 交叉编译会自动链入；更新 `assets/icon.ico` 后按构建段命令重新生成并提交。`.gitignore` 只忽略 `mygo_windows_*.syso`，不会忽略该资源文件。
- `ui.Tester` 可无窗口验证布局、配色、交互、滚动、环境变量锁定和 IME 状态，但不能替代 Windows 下真实 DirectWrite / IMM32 / 对话框 / D3D11 表现。
- schema 里 `PageAdvanced` 没有独立导航页：画面页用 `takeSettingsByKeys` / `takePageGroup` / `takeExpertSettings` / `takeRemainingGroups` 显式分组并去重（`rrb` 同时在 graphics 与 advanced，只渲染一次；`Group=expert` 统一归入折叠的「专家设置」组），新增 schema 键会按 `Group` 落入对应分组或带标题的兜底卡片，不会再被静默隐藏；`normalizeGroup` 同时兼容 `GroupDisplay`/`GroupStart` 这类常量名与 `display`/`start` 值；帧生成页与控制页使用同一兜底分组逻辑，概览页额外渲染 `PageOverview` 中非 `engine`/`console` 项。测试 `TestEverySchemaItemRenderedOnceOnItsPage` 遍历 schema 断言每个键在对应页面恰好渲染一次（含展开后的专家折叠组），`TestSchemaGroupsCoverEachPageExactlyOnce` 做分组级去重断言，`TestRawReflectionPlacedNearRayReconstruction` 断言 `rr_raw` 紧邻光线重建且可搜索，`TestDlcOwnedGroupingWhenPresent` 断言 `dlc_owned` 落在可读分组并可见。
- 专家设置折叠分组用 `settingsGroup.Collapsible` + `Key` 绑定 `App.graphicsExpertOpen` / `frameGenExpertOpen` 信号，在 `mgo.Dynamic` 内只在展开（或搜索命中强制展开）时才调用 `settingRow` 构建 81 行；搜索命中时标题显示「已自动展开」且点击标题不收起，清空搜索后回到用户之前的展开状态（默认收起）。
