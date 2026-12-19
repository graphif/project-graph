# 原生扩展 SDK v1

运行 `go run -tags mygo_nowebview ./cmd/project-graph`，在「扩展」中选择「安装思维导图示例」。也可以通过「从目录加载扩展」打开 `sdk/mindmap`。在命令面板执行「创建思维导图主题」，输入文字后回车。选中主题按 Ctrl+Alt+L 触发布局。扩展面板可调整间距和方向。通过设置的「创建」页选择分支预设，「画布」页选择 `mindmap:lod.semantic`。

[示例清单](mindmap/manifest.json) 声明对象、创建预设、绘制描述、LOD、快捷键和面板。类型由所有窗口共享，面板和命令在每个窗口独立注册。停用会取消交互并移除贡献。缺失类型保留字段和引用，重装后恢复编辑。

## 原生菜单

`menuEntries` 通过稳定 ID 引用扩展自身命令或 `menuProviders`。提供者返回的每个入口按 `when` 筛选。`menus` 中的挂载项引用 `menu` 和 `entry`，可用 `before` 或 `after` 指定顺序。饼盘使用从 0 开始的 `slot` 指定空槽。用户可以在菜单设置中调整入口位置。示例在「图形」菜单挂载创建命令，并根据是否有选区切换右键操作。

## WASM 布局接口

`entry` 指向包内的 WASM 文件，也接受十六进制编码的 `.hex`。清单需要声明 `graph.layout`。模块导出 `memory` 和清单 `export` 指定的函数，签名为 `(i32, i32) -> i64`。宿主在首次调用时实例化模块，将 UTF-8 JSON 写入偏移 65536，并传入地址与字节数。返回值高 32 位为输出地址，低 32 位为字节数。模块上限 8 MiB，线性内存上限 16 MiB，单向消息上限 4 MiB，单次调用超时 500 毫秒。

请求 `type` 为 `prg:layout.request`，`version` 为 1。`payload` 包含 `document`、`revision`、可移动的 `nodes`、从源到目标的 `children`、选区 ID 数组 `selection` 和面板字符串参数 `args`。宿主在提交前复核版本和移动能力。

示例返回树布局策略，由宿主计算层级和位置。显式面板间距优先。

~~~json
{"type":"prg:layout.tree","version":1,"payload":{"spacing":80}}
~~~

扩展可自行计算对象的世界坐标并一次性写回。每个键取自输入节点的 ID，位置指向对象左上角，未列出的对象保留当前位置。

~~~json
{"type":"prg:layout.positions","version":1,"payload":{"positions":{"node-id":[120,240]}}}
~~~

运行 `go test -tags mygo_nowebview -count=1 ./internal/extension ./cmd/project-graph` 验证示例、宿主资源限制、手势取消、跨窗口生命周期与 SFTP 工程往返。
