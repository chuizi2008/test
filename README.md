# Octopus 客户端

Go + Wails 桌面客户端，对接现有 Octopus 服务端（WebSocket + protobuf，端口 `7457`）。

文字、截图、文件。表情包不做。协议版本固定为 `2.0.2`，和服务端的版本检查一致。

## Windows

关闭窗口会缩到托盘，从托盘菜单退出。

```bat
wails dev
wails build
```

`config.json` 和默认的 `files` 目录都在程序所在目录。

## macOS

需要 macOS 14.5 或更新。关闭窗口会隐藏程序，点程序坞图标可以重新打开。菜单栏里的“退出”会结束程序。

```bash
wails build -platform darwin/universal
```

第一次打开若被拦截：系统设置 → 隐私与安全性 → 仍要打开。截图前需要允许“屏幕录制”。

能写进 `Octopus.app` 所在目录时，配置和文件放在那里；否则放在 `~/Library/Application Support/Octopus`。
