# GLOSSARY

本项目采用的领域与架构词汇规范。在 issue 标题、代码重构方案、单测与架构评审中请统一使用以下词汇，避免使用同义词漂移。

## 领域核心词汇

### Operator（算子）

对图像执行特定几何或像素变换的领域功能单元（`internal/ops/<operator>`，例如 `center` 居中、`padaspect` 比例扩边、`trim` 去边、`resize` 缩放、`crop` 裁剪、`cropaspect` 比例裁剪、`matting` AI 抠图、`split` 切片、`transcode` 转换）。每个算子对外提供同一个 `Config` + `Run`（单文件）+ `RunAll`（批量）契约。

### Recipe（变换配方）

算子内部可独立测试的纯内存计算：输入源尺寸或已摆正的 `image.Image`，输出目标尺寸、矩形、切割网格或新画布，不做文件 I/O（如 `resize.TargetSize`、`padaspect.CanvasSize`、`cropaspect.FrameSize` / `Rect`、`center.Recenter`、`split.Grid` / `EqualDivide`、`trim.Detect`）。UI 预览与批处理必须复用同一份 Recipe，保证所见即所得。

### Operation Runner（执行管线）

`internal/pipeline` 的落盘接缝，统管文件输出生命周期：`output.Policy` 决定目录与文件名，`pipeline.Emit` 在接缝后完整吸收独占占位、编码与幽灵文件清理。算子不直接写文件。

### Exclusive Allocation（独占占位）

利用操作系统底层的 `O_EXCL`（`os.OpenFile` 的 `O_CREATE|O_EXCL`）独占原子创建输出文件，同名文件自动递增 `(1)`，杜绝并发批处理时的重名覆写与竞争（`pipeline.AllocateFilePath` / `AllocateDir`）。

### Ghost File（幽灵文件）

独占占位阶段创建的 0 字节文件。若编码或落盘因故失败（含取消），执行管线必须立即 `unlink` 清理，确保磁盘零残留（`pipeline.RemoveGhost`）。

### Orientation（视向摆正）

`imageio` 在解码时统一应用 EXIF Orientation（JPEG/TIFF）与 `irot`/`imir`（WebP/AVIF），返回的像素与 `bounds` 始终是正向坐标系。任何几何计算不得再自行旋转。

### Batch Orchestrator（批处理协调器）

`ops.RunAll` 批处理调度引擎：受控并发 worker 池、按输入顺序返回结果、逐文件进度回调、单文件错误隔离与取消。算子只提供单文件 `Job`，不自行起协程池。

### Output Policy（输出规则）

`internal/output` 的纯命名决策：输出位置（同目录 / 子目录 / 自定义目录）、操作后缀（如 `_cropped`、`_nobg`）与转换同名保护（`_optimized`）。只计算路径，不做文件系统操作。

### Input Discovery（输入扫描摄取管线）

`internal/discovery` 统一文件摄取：单/多目标归一化、目录递归、不支持扩展名过滤、符号链接不跟随、深度截断记账与去重。调用方无需自己写遍历循环。

### GridGeometry（网格几何）

`split.Grid` / `split.EqualDivide` 的纯几何计算：切割线严格递增、端点按图像像素取整、瓦片拓扑有效性与 `MaxTiles`（500）上限。编辑器拖线时的实时计数与落盘使用同一份几何。

### Matting Engine（抠图引擎）

`matting.Engine` 对独立 worker 进程的封装（`internal/ops/matting`）：一个批次复用一次模型加载，串行送图，取消时终止进程。worker 与模型许可见 ADR 0008。
