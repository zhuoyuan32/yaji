# 雅记

本地优先的跨平台 Markdown 笔记应用，用 Go 与 [MyGo](https://github.com/egoist/mygo) 原生实现；macOS 为完整验证平台，Windows 与 Linux 提供实验性桌面构建。

界面、编辑器、公式与图表排版、文件读写都在 Go 内完成，不使用 Electron、WebView 前端或 npm；阅读视图与演示页复用仓库自带的静态页面资源。

## 功能

**写作与排版**

- 所见即所得、Markdown 源码、只读预览与可拖动分栏，⌘3 即时切换。
- CommonMark + GFM：表格、任务列表、删除线、脚注、自动链接、GitHub 警告块。
- TeX 数学排版；Mermaid 流程图／时序图／类图／状态图／活动图／用例图／组件图／gantt／mindmap；PlantUML 类图、时序图与状态图；Markmap 导图。
- 围栏代码高亮与语言标签；图片与网络图片灯箱；`:smile:` 短码 emoji。
- 中文与 emoji 输入、选区和撤销重做；Markdown 格式化只整理空白，不重写正文。
- 自动保存（停顿约 750ms）、编辑草稿异步备份与重启恢复。
- 外部修改自动重载；冲突时拒绝覆盖，可另存副本。

**组织与检索**

- 任意本地 Markdown 库，递归文件夹；新建、重命名、移动、整体移入废纸篓与恢复。
- 标题、路径、完整正文全文搜索，支持忽略大小写与多词匹配。
- 卡片墙、虚拟滚动笔记列表、置顶、按修改／创建时间或标题排序。
- 笔记历史（`.yaji-history`）预览与恢复；复制副本；独立编辑模式（⌘O）。
- `.txt` 与 `.md` 一样按笔记打开和编辑。

**外观与操作**

- 三栏布局，浅色／深色／跟随系统，多种皮肤，可调字体、字号、行距与透明度。
- 完整 macOS 菜单栏、窗口状态记忆、始终置顶、全局唤起快捷键。
- 界面支持简体中文、English、日本語、繁體中文。

**演示、同步与 AI**

- ⌘⌥P 全屏演示：Reveal 风格翻页、fragments、背景色／背景图、过渡与代码着色。
- WebDAV 双向同步：只读测试连接、基线哈希比较、冲突保留两份副本，不删除或改名笔记。
- AI 润色、总结、翻译、续写等动作，结果可替换到编辑器撤销栈；AI 问答抽屉按笔记保存对话。
- AI 与 WebDAV 密钥只写入 macOS 登录钥匙串。

## 快捷键

| 快捷键 | 动作 |
| --- | --- |
| ⌘1 / ⌘2 | 显示或隐藏侧栏 / 笔记列表 |
| ⌘3 | 在源码与所见即所得之间切换 |
| ⌘4 / ⌘⌥P | 演示 / 进入或退出全屏演示 |
| ⌘\ | 切换编辑与预览分栏 |
| ⌘/ | 搜索笔记 |
| ⌘F、⌘G、⇧⌘G | 编辑区查找、下一个、上一个 |
| ⌘N / ⇧⌘N | 新建笔记 / 新建文件夹 |
| ⌘O / ⇧⌘W | 进入独立编辑模式 / 返回笔记库 |
| ⌘S | 保存当前笔记 |
| ⌘D | 另存副本 |
| ⇧⌘P | 置顶或取消置顶 |
| ⇧⌘R | 重新载入当前笔记 |
| ⌘R / ⌘⌥R | 聚焦标题改名 / 在文件管理器中显示 |
| ⌘, | 打开设置 |
| ⌘⌥1–5 | AI 润色、总结、翻译、续写、逐句修订 |

## 环境与构建

macOS 13+（Universal：Apple Silicon 与 Intel），需要 Go 1.27.3+ 与 Xcode Command Line Tools。Windows 与 Linux 使用同一份 Go 源码交叉编译，无需 cgo。

```sh
# 开发运行
go run ./app

# 指定隔离测试库与设置文件
go run ./app -library /absolute/path/to/test-library -settings /absolute/path/to/test-preferences.json

# 构建当前平台
go tool mygo build

# 一次构建多个平台
go tool mygo build -platform darwin/universal,linux/amd64,windows/amd64
```

构建产物：
- macOS：`build/darwin-universal/雅记.app` 与 `yaji-native-0.1.0.dmg`（Apple Silicon 与 Intel 通用）。应用标识为 `com.zhuozhirong.yaji.native`，与正式版 `com.zhuozhirong.yaji` 数据独立。本地构建使用 ad hoc 签名，未做 Developer ID 签名与 Apple 公证。
- Windows：`build/windows-amd64/雅记.exe` 以及 NSIS 安装程序 `yaji-native-setup-0.1.0-amd64.exe`。
- Linux：`build/linux-amd64/` 下的 Debian 包、RPM 包、`yaji-native-0.1.0-linux-amd64.tar.gz`（含 `install.sh`）与 `PKGBUILD`。

### GitHub Actions

推送到 `main` 或手动触发 `Actions → Build Apps` 时，GitHub 会并行构建三个平台：

| 平台 | Runner | 产物 Artifact |
| --- | --- | --- |
| macOS Universal（arm64 + amd64） | `macos-15` | `yaji-macos-universal`：DMG 与应用 zip；同时运行 `go vet` 与测试 |
| Windows x64 | `windows-latest` | `yaji-windows-amd64`：便携 exe 与 NSIS 安装程序 |
| Linux x64 | `ubuntu-24.04` | `yaji-linux-amd64`：tar.gz、deb、rpm |

推送 `v*` 标签（例如 `git tag v0.1.0 && git push origin v0.1.0`）时，三个平台的产物会汇总到同一个 GitHub Release 中。

## 项目结构

```text
.
├── app/                   应用源码（package main）与内嵌资源
│   ├── assets/            SVG 图标与应用图标资源
│   ├── resources/         KaTeX 字体、应用图标
│   └── web/miaoyan/       阅读视图与演示页静态页面资源
├── vendor/                带补丁的 MyGo 源码与依赖
├── mygo.json              应用名、版本、bundle ID 与构建配置
├── DESIGN.md              界面设计约定
├── VENDOR-PATCH.md        对 MyGo 的 vendor 补丁说明
├── APP-ICON.md            应用图标核对记录
└── go.mod / go.sum
```

`vendor/` 内的补丁是应用正常排版与数据往返所必需的，构建时 Go 会自动使用它，无需 `-mod=vendor`；改动说明见 [VENDOR-PATCH.md](VENDOR-PATCH.md)。

## 数据与隐私

- 默认偏好：`~/Library/Application Support/雅记/preferences.json`。
- 默认示例库：`~/Library/Application Support/雅记/示例笔记库`。首次启动写入示例笔记，不会自动发现或连接正式雅记库；通过目录选择器明确选择的库会记入 `lastLibrary`。
- 笔记是普通 Markdown 文件；全文索引只在内存中，不创建额外索引文件。
- 保存前在库内 `.yaji-history` 备份旧内容；删除的记录在 `.yaji-trash`；未保存草稿在 `<settings>.drafts`。
- AI 与 WebDAV 凭据只存于 macOS 登录钥匙串；应用不连接更新服务器，也不上报使用数据。

## 开发与测试

```sh
go test ./...
go vet ./...
go test -race ./...

# 生成原生界面测试渲染图
YAJI_TEST_SCREENSHOT=/absolute/path/to/ui.png go test ./app -run TestNativeLayoutAndScreenshot -count=1
```

仅在端到端测试构建中启用 MyGo automation：

```sh
go build -tags e2e -o /tmp/yaji-native-qa ./app
MYGO_AUTOMATION=/tmp/yaji-native-qa.sock /tmp/yaji-native-qa -library /absolute/path/to/test-library
```

正式构建不包含 automation。

## 已知限制

- macOS 为完整验证平台；Windows 与 Linux 目前是实验性构建，尚未做真机验收：这两个平台暂未接入系统钥匙串（AI 服务商密钥与 WebDAV 密码不可用）、`!darwin` 下未启用文件夹无覆盖移动与系统废纸篓、pin 扩展属性与创建时间读取也受限（创建时间退回修改时间）。
- iCloud 同步、双向链接、语义搜索与附件导入尚未实现；WebDAV 只在本地测试服务器上验收。
- AI 服务商只在本机假服务上验收，真实第三方服务与 Ollama 尚未逐项实机验证；排版与交互也未做与 Swift 原版的 1:1 对齐。
- AppKit 自绘部件（标准窗口菜单、快捷键录制控件）和部分服务商／字体名称仍保持英文。
- 大库性能、超大文件、真实中文输入法候选窗与网络卷断线场景尚未验收。
- 应用未做 Developer ID 签名与公证；草稿恢复不覆盖断电等极端情况。

验收记录与历史截图保留在本地，不随本仓库发布。
