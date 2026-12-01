# ADR 0007: 原生 Go 重写（MyGo + Onevra）

- **状态 (Status)**: 已接受 (Accepted)
- **日期 (Date)**: 2026-11-05
- **上下文 (Context)**: 以功能垂直切片重写桌面端，替代 Node + Sharp + Web UI 运行时

## 背景 (Context)

现有实现由 TypeScript 算子、Express 本地服务与浏览器调线界面组成，运行时依赖 Node 与 `sharp`/ONNX。目标是以单二进制原生桌面应用交付，同时保留现有图像处理语义。

## 决策 (Decision)

采用 **MyGo + Onevra 全原生 Go 重写**，按功能切片交付，不按层迁移：

1. **模块布局**：`cmd/smartimage`（桌面 UI）、`cmd/smartimage-cli`（对比/批处理入口）、`internal/imageio`（编解码与视向摆正）、`internal/pipeline`（独占占位与命名）、`internal/ops/<operator>`（纯算子）。
2. **编码矩阵**：WebP/AVIF 由 `gen2brain/webp`、`gen2brain/avif`（wazero，纯 Go）；JPEG 目标由 `gen2brain/jpegli` 输出；PNG 使用标准库最佳压缩。不再保证与 `sharp`/MozJPEG 逐字节一致，质量基线以 golden 语料重新建立。
3. **UI**：`onevra` 仅经薄封装使用；画布类交互直接基于 MyGo `ui` 的 Canvas/Bitmap/手势，不等待上游组件。
4. **切片顺序**：S1 格式转换 → S2 缩放 → S3 去边/裁剪 → S4 居中 → S5 画布扩边 → S6 切片 → S7 原生切图编辑器 → S8 AI 抠图（决策点）→ S9 外壳集成。
5. **共存期**：Node 实现保持可用，作为行为对照与回退；全部切片验收后删除。

## 后果 (Consequences)

### 正向影响 (Positive)

- 单二进制分发，无 Node/Sharp 运行时；编码器的朝上像素尺寸由 `imageio` 统一保证。主程序保持纯 Go 可交叉编译；AI 抠图以独立 worker 与模型随安装包分发（见 ADR 0008）。
- 纯 Go 依赖可在任意平台交叉编译。

### 负向影响与代价 (Trade-offs)

- AI 抠图没有纯 Go 等价物；已选择独立 worker 进程（ADR 0008），代价是安装包包含 worker 与模型目录。
- `onevra` 公开 API 不稳定，升级风险集中在封装层。
- 输出质量与既有 `sharp` 基线不同，需要 golden 图像语料与人工验收。

## 实施进展 (Progress)

- 2026-11-05：P1 工作台闭环完成 `cmd/smartimage` 的 Native 工作台：拖拽/选择文件与文件夹、4 格式快速转换、逐文件缩略图与体积变化、取消/重试/移除、输出策略记忆、`--quick <format>` 一键入口与「发送到」脚本。
- 2026-11-05：P2 尺寸与边缘完成：新增 `internal/ops/resize`、`internal/ops/trim`、`internal/ops/crop`，共用 `internal/ops` 批量调度与 `internal/pipeline` 落盘；工作台按操作页独立保存参数与结果，队列行内预览目标尺寸。
- 2026-11-05：P3 构图完成：新增 `internal/ops/center` 与 `internal/ops/padaspect`，共享 `ops.Fill` 填充色与 trim 的主体包围盒探测；「构图」页以标签切换两个模式，扩边预览目标画布。
- 2026-11-05：P4 切图完成：新增 `internal/ops/split`（纯几何 `Grid`/`EqualDivide` + 切片落盘）与工作台「切图」页的原生画布编辑器；切割线按原图像素保存，预览位图长边最多 2048 px；每片居中复用 `center.Recenter`。
- 2026-11-06：P5 AI 抠图完成：worker 进程方案落地（ADR 0008），新增 `internal/ops/matting`、`worker/matting` 与「抠图」页；模型下载与 worker 构建脚本见 `scripts/`。
- 2026-11-06：P6 分发完成：采用 `go tool mygo build` 产出按用户安装的 NSIS 安装包（ADR 0009），worker、模型与 VC++ 运行库随包分发，安装器注册右键菜单与「打开方式」，卸载保留用户设置。P1–P6 全部交付。
- 2026-11-24：裁剪收敛为独立「裁剪」页：新增 `internal/ops/cropaspect`（按比例取最大裁切区、可再缩放到固定尺寸、画面中心/主体中心定位）与 `output.CropAspect`；「裁剪」页以标签切换 按像素 / 按比例 / 固定尺寸，四边像素裁剪由「边缘处理」迁入，该页只保留智能去边。
- 2026-11-25：裁剪框成为可编辑对象：八个手柄缩放（角锁比例）、框内拖动移动、滚轮或画布按钮以光标为中心缩放（1–8 倍，双击复位），尺寸标签同时显示裁切区与输出尺寸；`cropaspect.Config.Scale` 让批量按同一画面比例取框，从拼图里抠出某一格变成拖一次手柄；「按像素」页的同一个框也能拖能缩，拖边即改 inset。
- 2026-11-25：裁剪页改为预览驱动：原生画布画出选中图、裁剪框与主体探测框，拖动画布即可改位置，尺寸标在框上；「按比例」合并了固定尺寸（缩放到长边），定位/容差与画布共用同一份归一化中心，批量与预览始终一致。队列行可直接点选换图，与「预览」下拉联动，选中行带强调条；画布与队列的高度下限保证最小窗口下仍留出一行与操作栏；空队列时不显示预览选择与拖动提示。
- 2026-11-30：裁剪「按像素」页从四边距改为位置 + 尺寸（左/上/宽/高），直接输入源像素宽高即可取出精确区域并原位导出；同排加入「居中 / 主体居中」与「方形」锁，画布标签显示区域坐标，批量放不下时给出警告；「按比例 / 按像素」切换时把框换算过去而不是回到整图。四边距退为内部换算，拖动与落盘语义不变。设计与验收见 `.scratch/crop-exact-region/spec.md`。
- 2026-12-01：Node 实现完成使命并移除：删除 `src/`、`ui/`、`test/`、`bootstrap.js`、`run*.bat`、`start-ui.bat`、npm/ts 配置与旧打包脚本；README、GLOSSARY、BACKLOG 收敛为 Go 口径，ADR 0001–0006 标记为已被本决策取代。唯一有意未迁移的是原终端交互菜单（`run_interactive.bat`）：桌面工作台提供同等能力，命令行入口只保留批量转码。
- 2026-11-29：界面打磨：列表页预览面板加宽到 300 px，空态/载入/失败占位带图标并居中，图片带轮廓、透明区铺棋盘格；队列表头与「大小/状态」列像素对齐，状态徽标居中，选中行带强调条；裁剪与切图画布统一底色，透明图像同样铺棋盘格；从预览下拉框换图或返回裁剪页时，队列自动滚动到当前图片。
