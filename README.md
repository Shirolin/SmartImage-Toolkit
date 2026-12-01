<div align="center">

# SmartImage-Toolkit

**轻量级、智能的图片批量处理与格式转换工具链**

转换 · 抠图 · 切片 · 缩放 · 裁剪 —— 拖拽即用，本地运行，无需上传

![License](https://img.shields.io/badge/license-ISC-green)
![Go](https://img.shields.io/badge/go-1.27.3-blue)
![Platform](https://img.shields.io/badge/platform-Windows%2010%2F11-lightgrey)
![Tests](https://img.shields.io/badge/tested%20with-go%20test-00ADD8?logo=go&logoColor=white)

</div>

原生 Go 桌面应用（MyGo + Onevra），单文件分发，无 Node 运行时。支持 `WebP`、`PNG`、`AVIF`、`MozJPEG` 等现代与主流格式的相互转换，内建本地 AI 智能背景移除——图像数据不出本机。

## ✨ 功能总览

| 功能           | 说明                                                                                                                                 |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| 🔄 多格式转换  | `WebP` / `PNG` / `AVIF` / `MozJPEG` 互转，自动处理命名冲突                                                                           |
| 🧠 AI 智能抠图 | 独立 Rust worker + ONNX Runtime + U2-Net（快速 / 精细两档），完全离线                                                                |
| ✂️ 网格切片    | 原生画布调线：均分切割或自定义切割线，每片可选智能居中，单图最多 500 片                                                            |
| 📐 图像缩放    | 按宽度 / 高度 / 百分比等比缩放，或自定义宽高精确适配（cover / contain / fill / inside）                                              |
| 🎯 去边与裁剪  | 容差可调的智能去边；裁剪支持精确像素区域、按比例、固定尺寸三种模式，裁剪框可拖拽缩放                                              |
| 🖼️ 画布扩边    | 对齐目标比例 (16:9 / 9:16 / 1:1 / 4:5 / 自定义) 并缩小主体居中，四周留安全边距：Feed Flow/Omni 等图生视频前的预品处理                |
| ⚡ 批量并发    | 受控并发批处理，逐文件进度、单文件错误隔离与整批取消                                                                                 |

## 📦 环境要求

- [Go](https://go.dev/) **1.27.3 或更高**（构建与开发）
- Windows 10/11 x64（原生桌面 UI、发送到入口与 NSIS 安装包）
- 可选：Rust 工具链（构建抠图 worker，见「构建与分发」）

## 🚀 快速开始

```bash
git clone https://github.com/Shirolin/SmartImage-Toolkit.git
cd SmartImage-Toolkit
go run ./cmd/smartimage
```

| 命令                                                        | 说明                                   |
| ----------------------------------------------------------- | -------------------------------------- |
| `go run ./cmd/smartimage`                                   | 打开原生工作台                         |
| `go run ./cmd/smartimage --quick webp <路径...>`            | 打开并立即把文件/文件夹转成 WebP       |
| `go run ./cmd/smartimage <路径...>`                         | 打开并导入文件/文件夹                  |
| `go run ./cmd/smartimage-cli -format webp <路径...>`        | 命令行批量转码（含目录递归）           |
| `go test ./...`                                             | 质量门禁                               |

把图片或文件夹拖到工作台，或在「发送到」菜单里选择入口，都会进入同一个队列。

## 🛠️ 构建与分发

构建主程序并安装「发送到」快捷方式（当前用户，无需管理员）：

```powershell
go build -trimpath -ldflags "-s -w" -o bin/smartimage.exe ./cmd/smartimage
pwsh -File scripts/build-matting-worker.ps1   # 需要 Rust 工具链
pwsh -File scripts/fetch-matting-models.ps1   # 约 172 MB，验 SHA-256
pwsh -File scripts/install-sendto.ps1
# 移除：pwsh -File scripts/install-sendto.ps1 -Uninstall
```

制作安装包（worker、模型与 VC++ 运行库随包，约 195 MB）：

```powershell
pwsh -File scripts/package.ps1
# 产物：dist\windows-amd64\smartimage-setup-0.6.0-amd64.exe
```

安装包按用户安装到 `%LOCALAPPDATA%\Programs\SmartImage`，无需管理员；在「设置 → 应用」卸载，用户设置保留在 `%APPDATA%\SmartImage\settings.json`。安装器注册图片「打开方式」与两项右键菜单（「用 SmartImage 打开」「转成 WebP」）；未签名，首次运行会有 SmartScreen 提示。

抠图需要 `matting-worker.exe` 与 `models/` 和主程序放在同一目录（开发时 `models/` 在仓库根目录亦可）。缺少时其他功能照常使用，「抠图」页会给出提示。

## 🛠️ 开发

| 命令                      | 说明                                            |
| ------------------------- | ----------------------------------------------- |
| `go test ./...`           | 全量单元测试（质量门禁）                        |
| `go run ./cmd/smartimage` | 以开发模式启动工作台                            |
| `gofmt -l .`              | 检查格式（无输出即通过）                        |

提交 PR 前请确保 `go test ./...` 全绿。

### 项目结构

```text
SmartImage-Toolkit/
├── cmd/
│   ├── smartimage/             # 原生桌面工作台（MyGo + Onevra）
│   └── smartimage-cli/         # 命令行批量转码入口
├── internal/
│   ├── discovery/              # 文件/目录扫描与去重
│   ├── imageio/                # 编解码与 EXIF / irot 视向摆正
│   ├── ops/                    # 算子：transcode、resize、trim、crop、cropaspect、center、padaspect、split、matting
│   ├── output/                 # 输出位置、后缀与命名规则
│   ├── pipeline/               # 独占占位、编码落盘与幽灵文件清理
│   └── settings/               # 用户设置持久化
├── worker/matting/             # Rust + ONNX Runtime 抠图 worker
├── scripts/                    # worker 构建、模型下载、发送到与安装包脚本
├── docs/adr/                   # 架构决策记录
└── mygo.json                   # 安装包构建配置
```

## ❓ 常见问题

**Q：右键图片没看到工具入口？**
入口注册在「发送到」子菜单：右键图片 → 显示更多选项 → 发送到。若仍不存在，重新执行 `scripts/install-sendto.ps1`。

**Q：首次运行提示 SmartScreen 阻止？**
安装包暂未代码签名。点击「更多信息 → 仍要运行」；对外分发前需补证书。

**Q：抠图页提示缺少 worker 或模型？**
执行 `scripts/build-matting-worker.ps1` 与 `scripts/fetch-matting-models.ps1`，或安装随包分发的安装程序。模型缺失不影响转换、缩放、裁剪等其余功能。

**Q：AI 抠图首次运行很慢？**
首次使用需要加载模型，之后同一批次复用已加载的模型；对速度敏感可在「抠图」页选择快速档。

**Q：输出文件在哪里？**
默认写在原图同目录；可在工作台的输出策略中改为子目录（如 `converted/`、`cropped/`）或固定目录，设置会记忆到 `%APPDATA%\SmartImage\settings.json`。

## 📄 许可证及致谢

- 编码与图像处理：[gen2brain/webp](https://github.com/gen2brain/webp)、[gen2brain/avif](https://github.com/gen2brain/avif)、[gen2brain/jpegli](https://github.com/gen2brain/jpegli)、[disintegration/imaging](https://github.com/disintegration/imaging)
- 桌面 UI：[MyGo](https://github.com/egoist/mygo)、[Onevra](https://github.com/oneo-me/onevra)
- 抠图模型：[U²-Net](https://github.com/xuebinqin/U-2-Net)（许可见 [`docs/adr/0008-matting-worker.md`](docs/adr/0008-matting-worker.md)）
- 协议：[ISC License](./LICENSE)
