# Rec

[English](README.md) | **简体中文**

用 [NSGo](https://github.com/nsgo-dev/nsgo) 写的轻量录屏工具：选一块区域、一个窗口或整个屏幕，录制、裁剪，存成 MP4 或 GIF。

它介于 macOS 截屏工具栏和 OBS 之间：前者只能存 `.mov`，存到哪儿也不好找；后者是为直播做的。先做 macOS，Windows 和 Linux 随后。

## 状态

早期开发中，还不能用。

## 开发

需要 macOS 上的 Go 1.27.4 或更新版本。

```sh
cd apps/rec
go tool nsgo dev .     # 运行并热重载
go tool nsgo test .    # 无界面测试
```

## 许可证

[Apache-2.0](LICENSE)
