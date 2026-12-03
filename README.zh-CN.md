# Reel

[English](README.md) | **简体中文**

用 [NSGo](https://github.com/nsgo-dev/nsgo) 写的轻量录屏工具：选一块区域、一个窗口或整个屏幕，录制、裁剪，存成 MP4 或 GIF。

官网：[reel.nsgo.dev](https://reel.nsgo.dev)

它介于 macOS 截屏工具栏和 OBS 之间：前者只能存 `.mov`，存到哪儿也不好找；后者是为直播做的。先做 macOS，Windows 和 Linux 随后。

## 截图

<p align="center">
  <img src="apps/website/public/shots/tray-panel-default.png" alt="Reel 菜单栏面板" width="260">
  <img src="apps/website/public/shots/hud-bar-bottom.png" alt="Reel 录制控制条" width="520">
</p>
<p align="center">
  <img src="apps/website/public/shots/editor-default.png" alt="Reel 裁剪和导出面板" width="720">
</p>

菜单栏面板可以开始录制屏幕、窗口或区域，也会保留最近的录制。录制时浮动控制条不会挡住内容，处理面板可以先裁剪，再导出 MP4 或 GIF。

## 功能

- 录制拖出来的区域、整块显示器或单个窗口，存成 MP4（H.264，Mac 支持时也可以选 HEVC），30 或 60 fps，可以选择是否显示指针和点击高亮。
- 常驻菜单栏：点一下打开快捷面板，开始录制屏幕、窗口或区域，面板里列出最近三次录制，可以在访达中显示或复制。图标上显示倒计时和已录时长。
- 选区域时可以选宽高比（自由、16:9、9:16、1:1、4:3），可以移动、调整大小，也可以点要录的窗口；顶部的提示条告诉你怎么操作，并提供“取消”。
- 录制时有一条浮动控制条，显示时长，可以停止、重新开始或丢弃录制（可撤销）；它能收成一个小胶囊，也能拖到屏幕顶部。
- 停止后打开处理面板：给录制起名，裁掉开头和结尾，存成 MP4，或者存成 GIF（10、15、24 fps，原尺寸的 100%、75%、50%、25%）。“存储”把文件放进 `~/Movies/Reel`（或你选的文件夹）并在访达中显示，重名时加上“ 2”“ 3”；也可以“存储为”、复制文件，或者把文件拖出去。
- 放大：处理面板会在录制时点击的地方自动放大（“点击处自动放大”，默认打开）；时间轴下方的缩放轨道显示每一段放大，可以选中、拖两端改长短、设成 1.25×、1.5× 或 2×、删除，或者在播放头处添加。录制时按 ⌥⇧Z 在指针处标记一次放大，浮动控制条会闪一下放大图标表示已记下。预览会播放放大效果，存下来的 MP4 或 GIF 也一样。点击和标记目前在 macOS 上录制；Windows 和 Linux 随移植一起提供，在那之前可以手动添加放大。
- 记住上一次的区域和录制模式。
- 支持 16 种语言：英语、简体中文、繁体中文、日语、韩语、西班牙语、巴西葡萄牙语、法语、德语、俄语、意大利语、土耳其语、印度尼西亚语、越南语、泰语和波兰语。默认跟随系统语言，也可以在设置 › 语言里选择。

## 系统要求

- macOS 15 或更新版本，Apple 芯片。
- 屏幕录制权限。第一次启动时的引导会带你去系统设置；macOS 要在 Reel 重启后才让权限生效，引导也会替你重启。

Windows 和 Linux 版已经发布，支持 x64。Windows 需要 Windows 10 2004 或更新版本，和 macOS 一样，Reel 自己的窗口不会被录进去。Linux 版（.deb、Arch 软件包或 AppImage）通过桌面的 ScreenCast 门户和 PipeWire 录制，在没有门户的 X11 会话里则直接通过 X 服务器录制；Reel 的窗口会被录进去，所以录制时不显示控制条（从托盘图标或快捷键停止）；在 Wayland 下由系统的 ScreenCast 选择器选屏幕或窗口，区域则在一张定格的屏幕画面上拖出来。Linux 的预览需要 GStreamer 的 H.264 解码器（gst-libav）。这两个平台的版本都用自带的 LGPL 2.1 授权 FFmpeg 库编码，能打开硬件编码器时用硬件编码，否则用软件编码（Linux 上的 H.264 用 OpenH264）；设置 › 致谢和 [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) 写明了源码在哪里。

## 快捷键

| 场景 | 按键 | 作用 |
| --- | --- | --- |
| 任何地方 | ⌥⇧R（可在设置里修改；Windows 和 Linux 上是 Alt+Shift+R） | 开始选择区域；停止录制 |
| 录制时 | ⌥⇧Z（可在设置里修改；Windows 和 Linux 上是 Alt+Shift+Z） | 在指针处标记一次放大 |
| 选择时 | 拖动 | 选择区域；在区域里拖动可以移动它，拖角可以调整大小；按住 Shift 保持形状 |
| 选择时 | 点击窗口 / 空格 | 选择这个窗口 / 整块显示器 |
| 选择时 | 方向键、Shift + 方向键 | 把区域移动 1 或 10 个点 |
| 选择时 | Return / Esc | 开始录制 / 取消 |
| 倒计时 | 空格 / Esc | 立即开始 / 取消 |
| 处理面板 | Return 或 ⌘S、⇧⌘S | 存储、存储为 |
| 处理面板 | ⌘C | 复制文件 |
| 处理面板 | 空格 | 播放或暂停预览 |
| 处理面板 | Z | 选中播放头处的放大，没有就在那里添加一段 |
| 处理面板 | 1 / 2 / 3、Delete | 把选中的放大设成 1.25×、1.5× 或 2×；删除它（⌘Z 可以找回） |
| 处理面板 | Esc | 取消选中放大 |
| 处理面板 | Esc，然后 ⌘Z | 丢弃，6 秒内可以找回 |

## 构建与运行

需要 macOS 上的 Go 1.27.4 或更新版本。所有命令都在 `apps/reel` 里运行。

```sh
cd apps/reel
go tool nsgo build .   # 生成 dist/Reel-<版本>-macos_arm64/Reel.app
go tool nsgo test ./...
```

要录制就打开构建出来的 `Reel.app`：ScreenCaptureKit 只列出从应用包启动的应用，所以 `go tool nsgo dev .` 能运行界面，但录不了屏。macOS 按应用的签名记屏幕录制权限，默认的临时签名每次构建都要重新授权，所以开发录制功能时，请在 `nsgo.yaml` 里把 `sign.identity` 设成 Apple Development 证书。

录制真实屏幕的测试需要显示器，并且终端要有屏幕录制权限：

```sh
go test -tags integration ./recorder/ ./media/
```

## Reel for Chrome

`apps/chrome` 是 Reel for Chrome，一个 Chrome 扩展（Chrome 116 及以上）：录制当前标签页、一个窗口或整个屏幕，可带上标签页或系统的声音和麦克风，裁剪后存成 WebM、MP4 或 GIF，同样支持 16 种语言；设置页可以调倒计时、声音、画质、格式和 GIF 选项以及语言。Chrome 应用商店的页面即将上线；在那之前，从[最新发布](https://github.com/nsgo-dev/reel-app/releases/latest)下载 `reel-chrome-<版本>.zip`，解压后在 `chrome://extensions` 打开开发者模式，加载解压出的文件夹。每次发布都会和桌面版一起附上这个扩展，版本号相同。想自己用 [Bun](https://bun.sh) 构建的话，改为加载 `dist/extension`：

```sh
cd apps/chrome
bun install
bun run build   # 输出到 dist/extension
```

它保存什么、发送什么（什么也不发送）写在[隐私政策](https://reel.nsgo.dev/zh/privacy/)里。

## 官网

[reel.nsgo.dev](https://reel.nsgo.dev) 的源码在 `apps/website`（TanStack Start，预渲染成静态 HTML，从 `main` 发布到 GitHub Pages），需要 [Bun](https://bun.sh)：

```sh
cd apps/website
bun install
bun run dev     # http://localhost:3000
bun run build   # 静态站点输出到 dist/client
```

## 许可证

[Apache-2.0](LICENSE)
