# Project Graph 原生版开发计划

新版 Project Graph 定位为一个**以无限画布为核心、支持高度定制的原生图编辑器平台**。使用 Go + MyGo Native UI 从零实现。内置功能和第三方扩展尽可能共用注册机制、命令系统和能力接口。关闭 LOD 时以 240 Hz 为标准，启用 LOD 时以 120 Hz 为及格线，以实际呈现和输入响应为准。

本文是设计与验收计划。Go 片段描述拟议的应用接口，配置和协议示例用于约定行为。MyGo 的帧调度、绘制吞吐量、IME 和 WASM 开销需要原型实测。

| 主题 | 章节 |
|---|---|
| 架构与扩展 | [总体架构](#architecture) · [类型与继承](#types) · [扩展贡献点](#extensions) |
| 编辑体验 | [渲染](#render) · [命令与输入](#commands) · [运动与性能](#motion) |
| 数据与协作 | [PRG](#format) · [URI](#uri) · [文档会话](#documents) · [多人协作](#collab) |
| 实施 | [目录](#layout) · [开发顺序](#milestones) · [验收](#acceptance) |

<a id="architecture"></a>

## 1. 总体架构

### 1.1 独立分支与原生约束

所有 MyGo Native UI 界面的开发和修改都必须严格遵循 [MyGo 官方文档](https://mygo.run/llms.txt)。实现前必须查阅相关章节，按文档规定使用组件、布局和事件处理 API。

1. 记录原分支和基线提交，确认 `mygo-native` 分支名可用。先保存本计划，再从基线创建普通分支 `mygo-native`，使用独立 Git worktree 建立空白基线。之后在当前 `project-graph` 目录检出 `mygo-native`，旧工程和本地文件放到同级的 `project-graph-master` 工作树。
2. 在新工作树根目录核对绝对路径和分支。保留 Git 管理入口 `.git` 和本文件 `PLAN.md`，清空其余内容。单独提交空白基线，用 `git ls-files` 核验只有 `PLAN.md`。旧版通过 Git 历史查阅。
3. 按 [MyGo 入门文档](https://mygo.run/docs/getting-started.md) 核对当前 CLI 版本、Go 版本与 Native UI 模板。在空临时目录初始化原生模板，再将必要文件放到新分支根目录，保留本计划。锁定依赖版本，提交能启动原生窗口的最小工程。
4. 从第一天起禁止 WebView、浏览器运行时和网页前端，覆盖编辑器、设置、扩展面板、帮助和调试界面。检查模板、依赖启用路径和运行时窗口。MyGo 负责原生控件和 GPU 自绘。

节点种类、样式和各类节点可执行的操作以 `master` 分支为准，首次核对基线为 `f42560719c192e3aad6a50033da7743826350e62`。底层架构及本计划明确约束的行为以本计划为准。第 2.2 节的逻辑继承树用于描述类型关系，具体节点按上述基线逐类核对。

当前分支仍缺少的操作、呈现效果和兼容能力见 [与 master 的功能差异](MASTER_GAPS.md)。

独立编写全部实现、测试和资源。禁止复制、翻译、移植旧版代码或沿用旧 Controller 结构。旧工程兼容范围按第 6 节单独决策。

### 1.2 模块关系

~~~mermaid
flowchart TB
    subgraph Workbench[原生工作台]
        Windows[窗口、标签页、面板]
        Palette[菜单、快捷键、命令面板]
    end
    subgraph Platform[平台]
        Registry[注册表与配置]
        Commands[命令与上下文]
        Providers[URI 与文档提供者]
        Host[扩展宿主]
    end
    subgraph Editor[编辑器]
        Input[工具与交互会话]
        View[相机、动画与选择集]
        Render[渲染管线]
    end
    subgraph Engine[图引擎]
        Types[类型与能力]
        Tx[事务与历史]
        Store[文档模型]
        Index[空间索引]
    end
    Windows --> View --> Render
    Windows --> Providers
    Palette --> Commands
    Host --> Registry --> Types
    Host --> Commands
    Input --> Commands --> Tx
    Input --> View
    Types --> Tx --> Store --> Index --> Render
    Providers --> Tx
    Providers --> Files[本地、草稿、远程文件]
    Providers --> Sessions[扩展提供的文档会话]
~~~

| 核心概念 | 责任与生命周期 |
|---|---|
| Registry | 按种类管理定义、依赖与有效版本。每次注册返回可释放的句柄 |
| Contribution | 内置模块或扩展在加载时声明贡献，卸载时一次性回收 |
| Context | 按应用、窗口、编辑器、控件及会话作用域解析焦点与命令条件 |
| Transaction | 对一个文档的一组变化进行校验、原子提交和统一通知 |

### 1.3 核心与具体实现的依赖边界

**移除某类全部内置实现后，核心仍能编译、启动，并通过公开注册接口使用此前未知的第三方实现完成该类能力支持的工作。** 这条规则适用于文件系统、文档会话、StageObject 和第 10 节的全部贡献点。新增贡献点时同步提供第 13 节的替换测试。

| 位置 | 允许知道的内容 |
|---|---|
| 核心引擎、编辑器和通用工作台 | 抽象契约、能力 ID、实例状态和注册表解析结果 |
| 注册表与分派服务 | 将动态传入的 scheme、类型 ID 或策略 ID 作为不透明键查询；验证依赖与所有权 |
| 内置贡献模块、扩展和用户配置 | 自己提供或显式依赖的具体类型、协议、命令和策略 |
| 应用装配入口 | 加载哪些贡献模块、注入哪些默认选择，以及如何释放它们 |

核心可保存、传输和索引标识符。业务决策只依据公开契约、当前能力和操作结果。禁止按具体 ID、命名空间前缀、显示名称、实现类断言或硬编码白名单分支。缺少能力时隐藏或禁用相应动作并报告原因。缺少全部实现时工作台可进入空状态，等待注册。

### 1.4 数据所有权

一个资源对应共享文档，多个编辑器视图分别持有相机、选区、工具与交互会话。图引擎独立于 MyGo，可在无窗口环境执行查询、布局、事务和文件测试。

每个文档串行提交写入。耗时布局、保存、搜索与扩展计算使用不可变快照。后台结果带文档 ID 和源 revision，过期时由操作语义决定重算、合并或提示冲突。绘制只读已提交数据和交互预览。关闭最后一个视图时处理未保存修改，再取消任务、关闭会话和释放纹理。

<a id="types"></a>

## 2. 命名空间、类型继承与能力

### 2.1 Identifier

所有可注册、持久引用的定义使用 `namespace:path`。冒号左边标识拥有者，右边由一个或多个按点分隔的段组成。扩展 `a` 注册的 `a:b`、`a:b.c`、`a:b.c.d` 都合法。路径层级用于组织和检索，继承关系由显式的 `parent` 声明。

首版语法建议如下，先在 Go 和扩展 SDK 中用同一组样例验证。

~~~text
identifier = namespace ":" segment ("." segment)*
namespace  = segment ("." segment)*
segment    = [a-z0-9_][a-z0-9_-]*
~~~

- 固定小写 ASCII，区分完整段前缀，拒绝空段、空白、额外冒号、斜杠和隐式补全。解析错误指出具体位置。输入时一次解析，运行时使用驻留句柄，磁盘与协议始终写完整字符串。
- 保留 `prg` 给内置定义，扩展命名空间取清单中的稳定扩展 ID。加载时校验所有权，同类注册表内重复 ID 报错。引用其他命名空间允许，替换行为通过用户显式选择或受控覆盖点完成。扩展改名需要提供旧 ID 映射与迁移。
- 注册表按种类区分类型、命令、能力、属性、配置、渲染器、工具和提供者。例子包括 `prg:node.text`、`prg:graph.node.create`、`prg:render.lod.policy` 和 `mindmap:layout.tree`。对象实例使用稳定的文档内 ID，资源地址使用 URI。按字段类型选择解析器，避免把 `a:b` 当作资源地址。

### 2.2 舞台对象的逻辑继承树

~~~mermaid
classDiagram
    StageObject <|-- Entity
    StageObject <|-- Association
    Entity <|-- Node
    Entity <|-- Container
    Entity <|-- Drawing
    Node <|-- TextNode
    Node <|-- MediaNode
    Node <|-- ShapeNode
    Node <|-- ReferenceNode
    TextNode <|-- MarkdownNode
    TextNode <|-- LatexNode
    TextNode <|-- CodeNode
    MediaNode <|-- ImageNode
    MediaNode <|-- AudioNode
    MediaNode <|-- VideoNode
    Container <|-- Section
    Container <|-- Frame
    Drawing <|-- Freehand
    Drawing <|-- Path
    Association <|-- Edge
    Association <|-- HyperEdge
    Edge <|-- DirectedEdge
    Edge <|-- UndirectedEdge
~~~

连线方向、路由、笔画、首尾标记和标签分别建模。直线、贝塞尔曲线、正交折线和扩展路由可独立选择。切换路由时保留端点、标签和样式。

- 定义单父类型继承、多能力组合。例子为 `prg:object` → `prg:entity` → `prg:node` → `prg:node.text` → `kanban:task`。属性、默认值、测量、命中测试、编辑器和渲染行为可继承。子类型可以显式调用父行为。
- 注册阶段拓扑排序，拒绝循环、缺失依赖、不兼容的属性覆盖和未解决的能力冲突。生成扁平类型表。热数据按块存储，实例共享行为，扩展字段按需加载。类型版本与数据迁移函数随清单注册。

### 2.3 Type Registry

~~~go
type TypeDefinition struct {
    ID           Identifier
    Parent       Identifier
    Version      int
    Properties   PropertySchema
    Capabilities []Identifier
    Defaults     PropertyValues
    Behaviors    BehaviorOverrides
}

func RegisterTask(types *TypeRegistry) error {
    return types.Register(TypeDefinition{
        ID:      "kanban:task",
        Parent:  "prg:node.text",
        Version: 1,
        Properties: PropertySchema{
            "completed": BoolProperty(false),
            "priority":  IntProperty(0),
            "deadline":  StringProperty(""),
        },
        Capabilities: []Identifier{"kanban:checkable"},
    })
}
~~~

注册后 `IsA("prg:node.text")` 为真。任务节点继承文本测量和编辑行为，绘制时调用父渲染器后叠加勾选框，命中测试优先处理勾选区域。向其他类型附加属性时以完整 Identifier 隔离。版本迁移逐级执行，校验成功后才替换原数据。

### 2.4 Capability 组合

~~~go
type Resizable interface {
    Resize(tx *Transaction, id ObjectID, bounds Rect) error
}

type Editable interface {
    BeginEdit(ctx *EditContext, id ObjectID) (EditSession, error)
}

type Connectable interface {
    Ports(view ObjectView) []Port
}

type Measurable interface {
    Measure(ctx *MeasureContext, view ObjectView) Size
}

type HitTestable interface {
    HitTest(ctx *HitTestContext, view ObjectView) HitResult
}
~~~

| 能力组 | 内置能力路径，均使用 `prg:` 前缀 | 对应行为 |
|---|---|---|
| 交互 | selectable、movable、resizable、rotatable | 选择、拖动、控制柄与旋转 |
| 内容 | editable、measurable、styleable | 编辑器、尺寸测量、属性面板 |
| 结构 | connectable、containable、container、collapsible | 端口、成员关系、折叠 |
| 展示 | exportable、animatable | 导出与时间驱动效果 |

### 2.5 StageObject 的开放类型契约

`StageObject` 是最小公共契约，包含稳定实例 ID、类型标识、数据版本和可保留的属性。第 2.2 节的树描述内置贡献之间的继承关系。第三方可直接实现根契约，自行定义父类型和子类型，无需继承文本节点或任何内置具体类。`IsA` 可供声明了类型依赖的贡献模块使用，通用工具通过能力解析行为。

| 核心操作 | 从注册表或实例获取的信息 |
|---|---|
| 视口裁剪、悬浮与框选 | 空间边界、精确命中和可选中能力，支持非矩形与不参与空间索引的对象 |
| 移动、调整尺寸、编辑 | 查询可用操作和约束，调用行为生成事务；多选时按命令声明检查全部或筛选可操作对象 |
| 连线、布局、分组 | 端口、关系端点、成员和容器约束，允许扩展提供全新的关系类型 |
| 绘制与属性面板 | 解析渲染器、测量行为、LOD 和属性 Schema，实例可动态禁用某项能力 |
| 保存、历史与同步 | 依据通用对象记录和变化描述处理 ID、引用和字段，保留未知扩展数据 |

例如，普通文本和雷达图都可以提供 `prg:resizable`。通用缩放手柄调用同一接口，由各自的行为决定是否锁定纵横比。撤销重做重放已提交的变化，避免重新调用已卸载的扩展。依赖失效时撤销其派生行为和缓存，保留可恢复的对象记录。

### 2.6 数据布局与查询

| 数据 | 存储建议 | 访问模式 |
|---|---|---|
| 热数据 | 连续的几何、类型句柄、样式句柄和可见性标志 | 视口查询、命中、每帧绘制 |
| 普通数据 | 文本、端口、端点、容器成员表和邻接表 | 编辑及缓存失效 |
| 冷数据 | 详情、附件、元数据和扩展属性 | 按需读取 |

持久 ID 跨保存和协作保持稳定，运行时句柄包含槽位与 generation，避免槽位复用后旧引用指向新对象。十万个同类节点共享一份行为表。用相同负载比较按对象、按字段和分块混合布局。命中先查询包围盒，再精确计算形状或曲线距离。拖动期间合并原索引和临时变换结果，提交后只更新受影响的节点与邻接边。

<a id="render"></a>

## 3. 可替换的渲染管线

### 3.1 绘制边界

舞台使用一个自定义绘制区域，外围界面和活动文本编辑器使用 MyGo Native UI。世界坐标采用 float64，相机附近做原点转换。节点和连线分别建立空间索引，先比较动态 AABB 树与 R-tree 的查询和更新成本。

渲染顺序为视口查询 → 可见性裁剪 → LOD → 样式与几何 → 分层绘制队列 → 批量提交。渲染器、路由、LOD 策略和绘制层均可注册。绘制层通过 before/after 指定依赖，注册时检查环。按变化范围失效文字排版、路径、图片和离屏缓存。

~~~mermaid
flowchart LR
    Camera[相机] --> Visibility[可见集] --> LOD[细节策略]
    LOD --> Styles[样式解析] --> Geometry[几何与文字缓存]
    Geometry --> Queue[分层队列] --> Batch[批处理] --> GPU[MyGo 绘制]
~~~

~~~go
type VisibilityProvider interface {
    Query(view ViewState, output *VisibleSet)
}

type LODPolicy interface {
    Evaluate(view ViewState, object ObjectMetrics) DetailLevel
}

type NodeRenderer interface {
    Draw(ctx *DrawContext, node NodeView)
}

type EdgeRouter interface {
    Route(ctx *RouteContext, edge EdgeView) Path
}
~~~

装配配置提供默认实现，类型注册可声明专用实现，用户可按类型显式替换。解析结果以类型、配置版本和注册表版本缓存。扩展停用时恢复最近可用的父类型实现或当前注册的默认值。全部缺失时显示占位并在设置页标明失效选择。

### 3.2 三层 LOD 自定义

1. 设置面板提供总开关、完整细节、屏幕尺寸、自适应和密度模式。文本、图标、标签、阴影分别设阈值。
2. 声明式规则按类型和屏幕高度细化。优先使用精确类型，再回溯最近的祖先；同类型多条规则按声明顺序首个命中生效。
3. 扩展提供策略，例如 `mindmap:lod.semantic`，按完整内容、标题、关键词、分组名称、区域统计、整体拓扑逐级缩减信息。

~~~json
{
  "prg:render.lod.policy": "prg:lod.screen-size",
  "prg:render.lod.hysteresis": 0.15,
  "prg:render.lod.preserve-selected": true,
  "prg:render.lod.rules": [
    { "type": "prg:node.text", "maxHeightPx": 6, "detail": "silhouette" },
    { "type": "prg:node.image", "maxHeightPx": 100, "detail": "thumbnail" }
  ]
}
~~~

用户可关闭 LOD、调整阈值或选用扩展策略。规则按类型和继承关系预编译，支持语义聚合与切换迟滞。自定义策略通过预计算、声明式规则或批量评估执行。渲染热路径禁止逐对象等待 WASM、网络或磁盘。测试报告注明所用策略和实际细节等级。

| 初始屏幕高度 | 默认绘制 | 主要节省 |
|---|---|---|
| ≥ 32 px | 全部细节 | 使用缓存的文本与图像 |
| 16～32 px | 简化文字和主体 | 阴影、次要标记 |
| 6～16 px | 主体、颜色、简化连线 | 文字排版与细曲线 |
| 2～6 px | 色块或点 | 边框和复杂形状 |
| < 2 px | 按空间聚合密度 | 逐对象绘制 |

区间下界包含、上界排除。临界区使用上一帧等级和迟滞值。编辑目标始终保持可见，选中节点和搜索结果可提升细节。用户关闭 LOD 时记录完整细节性能。

### 3.3 绘制层与缓存失效

| 顺序 | 内容 | 更新条件 |
|---|---|---|
| Background / Grid | 背景、点阵、网格 | 主题、相机、像素密度 |
| Section / Edge | 区域底色、路径、箭头 | 端点、路由或几何变化 |
| Node / Label | 主体、图片、文字 | 样式、字体、内容、LOD 变化 |
| Selection / Interaction | 选区、手柄、吸附线 | 工具或输入变化 |
| Effect / Overlay | 舞台特效、世界坐标标注、远程光标等与图内容绑定的覆盖物 | 活跃动画或临时状态 |

画布只绘制舞台内容。菜单栏、右键菜单、饼状菜单及其子菜单、提示和自定义预览统一由 MyGo Native UI 承载。禁止通过 Stage Render Pass、离屏 Canvas 或扩展绘制指令实现菜单。菜单不参与舞台裁剪、LOD、命中索引、缩略图或图形导出。

~~~json
{
  "id": "analytics:pass.heatmap",
  "after": ["prg:pass.node"],
  "before": ["prg:pass.selection"]
}
~~~

同层批处理保持遮挡顺序，离屏缓存设置纹理预算和淘汰规则。背景网格、影子、路径和字形分别测量开销。优先验证公开绘制接口，若实测指令生成或提交超过预算，再评估底层批处理接口。

### 3.4 设置作用域与配置档

- 设置按默认值、用户、配置档、工作区、文档、视图、临时覆盖逐级解析。每个设置声明允许的作用域，界面可显示当前值的来源。文档只能覆盖允许共享的展示项。

配置档可组合主题、快捷键和渲染偏好。高性能档减少阴影与特效，演示档使用完整细节和隐藏辅助面板，知识图谱档启用语义聚合，极简档关闭背景装饰。切换时向相关模块发布一次配置差异，并显示当前配置的具体来源。

<a id="commands"></a>

## 4. Command、快捷键与交互会话

### 4.1 命令注册与执行

命令声明稳定 ID、本地化标题、参数 Schema、启用条件、处理函数与取消方式。命令面板、快捷键、菜单、工具栏、宏、CLI 和扩展调用同一执行入口。执行时重新校验参数、文档权限及上下文。异步结果绑定原文档和起始版本，提交前检查文档仍有效。

~~~go
type Command struct {
    ID          Identifier
    Title       LocalizedString
    Category    LocalizedString
    Description LocalizedString
    Arguments   ArgumentSchema
    Enablement  Expression
    Execute     CommandHandler
}

type CommandContext struct {
    Window    WindowID
    Workspace WorkspaceID
    Editor    EditorID
    Document  DocumentID
    Selection SelectionSnapshot
    Source    CommandSource
}

type CommandHandler func(context.Context, CommandContext, Arguments) (Result, error)

func RegisterDelete(commands *CommandRegistry) error {
    return commands.Register(Command{
        ID:         "prg:graph.node.delete",
        Title:      T("command.deleteNode"),
        Enablement: When("prg:selection.nodes > 0 && !prg:document.read-only"),
        Execute: func(ctx context.Context, cmd CommandContext, args Arguments) (Result, error) {
            return DeleteNodes(ctx, cmd.Document, cmd.Selection)
        },
    })
}
~~~

| 类别 | 命令示例 |
|---|---|
| 工作台 | `prg:workbench.commands`、`prg:workbench.settings`、`prg:workbench.sidebar.toggle` |
| 文件 | `prg:file.new`、`prg:file.open`、`prg:file.save`、`prg:file.save-as` |
| 编辑 | `prg:editor.undo`、`prg:editor.redo`、`prg:editor.delete-selection` |
| 图对象 | `prg:graph.node.edit`、`prg:graph.edge.reverse`、`prg:graph.edge.set-route` |
| 布局 | `prg:layout.tree`、`prg:layout.force-directed`、`prg:layout.align-left` |
| 相机 | `prg:camera.zoom-in`、`prg:camera.fit-selection`、`prg:camera.reset` |
| 扩展贡献示例（M10） | `collab:room.create`、`collab:room.join`、`collab:room.leave` |

### 4.2 Context Key 与快捷键解析

- Context Key 沿应用、窗口、编辑器、控件和交互会话逐层解析。表达式语法支持命名空间，预编译并按依赖更新。快捷键的 `when` 决定匹配，命令的启用条件约束所有入口。
- 快捷键使用前缀树支持多段组合、超时、取消和平台差异。用户覆盖优先于扩展及默认绑定，同级按显式权重和声明顺序决胜。支持禁用默认绑定、录制、冲突检查与匹配追踪。命令面板可检索标题、ID 和当前快捷键。

| Key | 类型 | 含义 |
|---|---|---|
| `prg:editor.focus`、`prg:input.focus`、`prg:input.composing` | bool | 画布、文本控件和输入法状态 |
| `prg:selection.count`、`prg:selection.nodes`、`prg:selection.edges` | number | 总数、节点数、连线数 |
| `prg:selection.type` | string | 单一类型 ID 或混合选择状态 |
| `prg:tool.active`、`prg:interaction.state` | string | 工具 ID 与交互阶段 |
| `prg:resource.scheme`、`prg:platform` | string | 当前资源协议与系统；具体协议匹配仅供用户和贡献模块使用 |
| `prg:document.read-only`、`collab:connected` | bool | 写入权限；后者仅由 M10 扩展注册并维护 |

通用命令以 `hasCapability('prg:document.save')`、`hasCapability('prg:resource.watch')` 等表达式控制可用性。保存由当前会话解释。对象命令按选区能力启用；第 4.1 节针对节点的命令属于节点贡献模块。能力变化时重新求值，执行前再次校验。

`keybindings.json` 示例

~~~json
[
  {
    "key": "ctrl+shift+p",
    "command": "prg:workbench.commands"
  },
  {
    "key": "enter",
    "command": "prg:graph.node.edit",
    "when": "prg:editor.focus && prg:selection.nodes == 1 && !prg:input.composing"
  },
  {
    "key": "ctrl+k ctrl+c",
    "command": "prg:graph.node.set-color",
    "when": "prg:editor.focus && prg:selection.count > 0 && !prg:input.composing",
    "args": { "color": "#ff6b6b" }
  }
]
~~~

支持单键、按下、释放、长按、修饰键与鼠标组合。等待下一段时在状态栏显示前缀和候选，Esc 取消，超时按第 4.6 节处理。排查面板展示原始键位、作用域、命中候选和每个条件的结果。文本输入期间优先交给原生控件处理组合输入和编辑快捷键。

### 4.3 Quick Access 与宏

| 输入 | 入口 |
|---|---|
| `> 自动布局` | 命令面板，默认 Ctrl+Shift+P |
| 无前缀 | 文件与最近工程 |
| `@ 项目开发计划` | 当前图的节点搜索 |
| `# 待完成` | 标签 |
| `: 1200, -800` | 跳转世界坐标 |
| `= 2560 / 240` | 数学计算 |
| `?` | 列出已注册的快速访问提供者 |

~~~json
{
  "id": "user:organize-selection",
  "title": "整理选中节点",
  "commands": [
    { "command": "prg:layout.align-left" },
    { "command": "prg:layout.distribute-vertical", "args": { "spacing": 40 } },
    { "command": "prg:camera.fit-selection" }
  ]
}
~~~

用户宏由用户级注册器管理 `user` 命名空间。检测递归调用，顺序等待每步完成。可事务化的同文档修改合并为一次撤销，任一步校验失败则回滚该组。相机操作在提交后执行，涉及外部副作用的命令单独标出执行边界。

### 4.4 输入路由与一次拖动

- 原生输入按焦点、IME、指针捕获、活动会话、当前工具路由。拖动期间只更新临时变换和命中预览，释放时提交一次事务，取消时丢弃预览。合并连续位置采样，累计滚轮增量，保留按键边沿与手绘必要采样。
- 文档写入经过 Transaction，原子产生 ChangeSet，驱动历史、空间索引、渲染失效、保存与扩展通知。命令只表达用户意图。相机和面板操作留在视图状态中。

~~~mermaid
stateDiagram-v2
    [*] --> Idle
    Idle --> Pressed: 按下并命中
    Pressed --> Idle: 点击完成
    Pressed --> Dragging: 越过拖动阈值
    Dragging --> Dragging: 更新预览与吸附
    Dragging --> Commit: 释放
    Dragging --> Cancel: Esc 或丢失捕获
    Commit --> Idle: 提交事务
    Cancel --> Idle: 丢弃预览
~~~

选择、平移、连线、手绘、文本和分组工具根据命中结果启动移动、框选、缩放、创建连接或输入会话。会话持有起始选区、坐标、修饰键和捕获句柄。切换工具、失焦和关闭窗口时明确提交或取消并释放捕获。

| 变化 | 更新范围 |
|---|---|
| 颜色 | 样式与相关绘制数据 |
| 文字 | 排版、尺寸、邻接边及索引 |
| 位移 | 几何、空间索引、邻接边 |
| 详情 | 详情面板和标记 |
| 选择、相机 | 交互层或视口查询 |

移动 5,000 个节点的布局命令提交一次批量事务。历史记录仅存必要的正向与逆向数据，连续输入按编辑会话合并，设置内存预算和检查点。

### 4.5 画布手势如何选择创建类型

**手势绑定决定执行哪个命令，创建预设决定实例化哪种对象，类型贡献提供实际工厂。** 设置页在「画布 → 创建行为」分别列出空白双击、右拖到目标、右拖到空白、右键单击连接。每行可选择已注册的预设、每次询问或禁用，也可为特定工具、修饰键和端口添加覆盖规则。展示当前生效的规则、来源和实际类型。

#### master 行为基线

参考 `f4256071` 的 `ControllerEntityCreate.tsx`、`ControllerNodeConnection.tsx`、`StageManager.connectMultipleEntities`、`StageNodeConnector.tsx` 和 `Settings.tsx`。以下是初始配置要覆盖的用户行为，按新工具会话和贡献机制独立实现。

| 输入 | 默认结果 |
|---|---|
| 左键双击可创建的空白 | 创建文本节点并进入编辑；可关闭。按住反引号或中文键位的「·」双击时创建连接点 |
| 双击已有对象、关系或分组标题 | 交给命中对象的动作。容器内部空白携带所属容器；绘制或空格平移期间跳过创建 |
| 从可连接对象右拖到已有目标 | 创建普通 LineEdge，使用默认线型与箭头；释放时按住 C 创建 Catmull–Rom 样条关系 |
| 从可连接对象右拖到空白 | 新建文本节点、建立普通连接并编辑新节点。此路径独立配置，默认不套用拖到已有目标的 C 规则 |
| 已选源对象后右键单击未选目标 | 启用点击连接时按 `rightClickConnectEdgeType` 选择普通或圆弧关系，默认圆弧。其余普通右击按上下文菜单规则处理 |

#### 创建预设与绑定

`creationPresets` 和 `gestureBindings` 是公开贡献点。预设引用注册类型和初始化参数，可单独指定关系路由、箭头、样式和创建后的动作。普通连接的语义、端点约束和曲线外观分别配置。需要独立控制点或特殊数据的关系也能注册为独立类型。下例展示默认配置中的主要规则，具体类型 ID 只出现在贡献声明和配置中。

~~~json
{
  "creationPresets": [
    { "id": "prg:create.text", "type": "prg:node.text", "after": "edit" },
    { "id": "prg:create.point", "type": "prg:node.point" },
    { "id": "prg:create.line", "type": "prg:edge.line" },
    { "id": "prg:create.spline", "type": "prg:edge.catmull-rom" },
    { "id": "prg:create.arc", "type": "prg:edge.arc" }
  ],
  "gestureBindings": [
    { "gesture": "primary.double.empty", "command": "prg:object.create", "args": { "preset": "prg:create.text" } },
    { "gesture": "primary.double.empty", "held": ["backquote"], "command": "prg:object.create", "args": { "preset": "prg:create.point" } },
    { "gesture": "secondary.drag.target", "command": "prg:relation.create", "args": { "preset": "prg:create.line" } },
    { "gesture": "secondary.drag.target", "held": ["c"], "command": "prg:relation.create", "args": { "preset": "prg:create.spline" } },
    { "gesture": "secondary.drag.empty", "command": "prg:relation.create", "args": { "preset": "prg:create.line", "targetPreset": "prg:create.text" } },
    { "gesture": "secondary.click.target", "command": "prg:relation.create", "args": { "preset": "prg:create.arc" } }
  ]
}
~~~

例如，思维导图配置档可将双击和拖到空白的 `targetPreset` 分别指定为 `mindmap:create.topic`，将关系预设改为 `mindmap:create.branch`。用户也可只改双击，右拖到空白仍按自己的目标预设执行。扩展注册新类型只增加候选，默认绑定由配置档或用户显式选择。

#### 解析、预览与提交

1. 输入层按系统双击时间和距离识别双击。右键按下记录屏幕起点、世界坐标、命中端口和源集合。超过系统拖动阈值后锁定拖动，缩放倍率不影响手势分类。未越过阈值只走单击路径。从空白起拖交给当前工具的其他绑定。
2. 从已选源起拖使用选区中全部可连接对象，从未选源起拖只用命中对象。区分有效端口、不可连接对象和真实空白，避免在无效目标上误建节点。端口可根据位置、轨迹和自身几何提供锚点。
3. 指针捕获期间由当前工具优先处理；通用手势按第 3.4 节配置作用域覆盖同一绑定，再筛选手势、`when`、按住键和端口条件。精确按住键优先于无条件规则，其次按显式优先级和稳定声明顺序决胜。禁用规则阻断回退。按住键取当前物理状态，支持拖动期间按下或松开 C 并立即更新预览。
4. 解析器返回创建计划，包含命令、预设、源、目标或新建目标描述、容器、端口和初始化参数。工厂的只读预检负责类型兼容、方向、自环、重复连接、多源基数和权限。询问模式列出可用候选及不可用原因；预设缺失时提示重新选择，禁止悄悄创建其他类型。
5. 预览使用同一创建计划。释放时按最终命中与按键状态重新校验，若注册项失效或端点已删除则取消并说明原因。新目标、容器归属和所有关系在一次事务中提交；任一失败整体回滚。按 Esc、失去捕获或取消选择时清理预览。成功后才进入编辑，一次撤销可移除整次创建。

### 4.6 连续按键、组合键与持续动作

#### master 行为基线

参考 `f4256071` 的 `shortcutKeysRegister.tsx`、`KeyBindsUI.tsx`、`utils/emacs.tsx` 和 `textNodeSmartTools.tsx`。现有序列从事件队列尾部匹配，优先执行满足条件的最长序列，等长且条件成立的绑定可一起触发。持续动作另行处理，仍允许同一按键参与序列。

| 用户输入 | 规范写法 | 条件与行为 |
|---|---|---|
| ttt | `t t t` | 选中支持文本宽度模式的对象，切换自动宽度与手动宽度。手动初值按默认字符数 × 字号 + 两侧内边距计算，恢复自动时重新测量 |
| ww | `w w` | 纯键盘模式开启且选中可连接对象时，将树形预设方向设为向上。旧注册值 `W W` 的字母会转小写，Shift 需显式声明 |
| 按住 W | `w`，持续动作 | 按下开始向上移动相机，释放停止，不等待序列超时 |
| 22 | `2 2` | 至少两个可对齐实体时底对齐；选中可调整端点的线边时将连接位置改为向下 |
| t22 | `t 2 2` | 对选中的可连接对象向下调整子树；命中时消费三步，避免再执行后缀 `2 2` |
| Ctrl+K 后 Ctrl+C | `ctrl+k ctrl+c` | 两个带修饰键的步骤，可绑定参数化命令 |

#### 可编辑绑定示例

配置用空格分步，`+` 组合同时按下的修饰键和主键。录制器把三次独立的 T 键按下显示为 `T → T → T` 并保存为 `t t t`，避免拆分 `enter` 等具名键。以下选区计数由相应能力贡献提供，绑定限定在可接收画布快捷键的作用域。

~~~json
[
  { "key": "t t t", "command": "prg:text.toggle-width", "when": "prg:selection.width-mode > 0" },
  { "key": "w", "trigger": "continuous", "command": "prg:camera.move-up" },
  { "key": "w w", "command": "prg:tree.direction-up", "when": "prg:keyboard-only && prg:selection.connectable > 0" },
  { "key": "2 2", "command": "prg:layout.align-bottom", "when": "prg:selection.alignable >= 2", "group": "prg:sequence.down" },
  { "key": "2 2", "command": "prg:edge.endpoint-down", "when": "prg:selection.adjustable-edges > 0", "group": "prg:sequence.down" },
  { "key": "t 2 2", "command": "prg:tree.layout-down", "when": "prg:selection.connectable > 0" }
]
~~~

#### 匹配状态机

1. **采样。** 每个编辑器维护独立的按键状态和候选序列。规范化字母、修饰键与键位别名。单独按修饰键不推进序列。自动重复的 keydown 不计步，重复同键必须先释放。文本框、输入法组合和模态控件优先处理输入。
2. **持续通道。** 首次按下即启动持续命令并持有可停止的会话；松开、失焦、切换工具或卸载时只停止一次。相机按帧采样状态。默认允许 `w` 同时进入序列，因此快速 `ww` 期间也会有短暂相机输入。用户可用 `when` 在纯键盘模式下关闭相机绑定。
3. **序列通道。** 编译前缀树并保留可用后缀。每次有效按下推进候选，同时允许从当前键开始新候选。结合 `when` 和命令启用条件选择最长可执行匹配。`t 2 2` 条件不成立时仍检查 `2 2`。执行后消费匹配输入，禁止同一组按键重复触发短序列。
4. **等待与回退。** 若短命令也是可用长序列的前缀，暂存短命令。每步间隔由 `prg:input.sequence-timeout-ms` 配置，初始值 800 ms，0 表示不限时。超时执行仍有效的完整短命令；只有未完成前缀时丢弃。失配时先结算仍有效的短命令，再从根处理未消费的按键。普通无歧义单键立即触发。
5. **同长冲突。** 默认按第 4.2 节优先级选一个。仅当胜出规则显式声明 `group` 时，执行同一优先级、同组、同序列且仍满足条件的绑定。混选多个实体和线边时，两条 `2 2` 规则按声明顺序共用选区快照并合并为一笔事务。用户的独立覆盖可直接替换该组。
6. **取消与提示。** Esc、失焦、切换文档、开始 IME 组合、选区变化或重新加载绑定时清空候选与计时器，不执行暂存动作。显示已输入步骤、下一步候选及剩余等待时间。排查器记录连续通道、命中长度、条件过滤、分组和消费结果。

### 4.7 菜单栏、右键菜单与饼状菜单

**菜单项引用 Command，菜单定义决定入口、布局和显示条件。** 同一个命令可在多个菜单出现，也可用不同参数出现多次。删除菜单项只删除这一处入口。没有快捷键的命令也可直接加入菜单。菜单、快捷键、命令面板与宏统一通过 Command Service 执行，菜单组件不调用具体业务处理器或模拟按键。

#### 现有行为与新模型

参考 `master` 基线 `f4256071` 的 `Settings.tsx`、`global-menu-content.tsx`、`context-menu-content.tsx`、`pie-menu.tsx`、`ControllerContextMenu.tsx` 和三个菜单自定义页面。保留菜单树、最近文件、分组、色板、多个饼盘和松开确认。将当前分散的快捷键回调和特制菜单项收敛为共享的命令引用、动态条目和三种原生视图。

~~~mermaid
flowchart LR
    Builtin[内置贡献] --> Registry[菜单注册表]
    Ext[扩展贡献] --> Registry
    Registry --> Resolve[合并布局与用户覆盖]
    Config[配置档与用户补丁] --> Resolve
    Context[调用上下文与能力] --> Model[解析可见性、可用性与选中状态]
    Resolve --> Model
    Model --> Bar[菜单栏]
    Model --> Popup[右键菜单]
    Model --> Pie[饼状菜单]
    Bar --> Execute[Command Service]
    Popup --> Execute
    Pie --> Execute
~~~

| 概念 | 约定 |
|---|---|
| Menu | 稳定 ID、展示形式 `bar/context/pie`、挂载位置和布局参数。允许一个位置按上下文选择不同菜单 |
| Entry | 一处入口的稳定 ID，独立于 Command ID 和显示文字。可覆盖标题、图标、提示、`when` 和排序 |
| Action | `command + args` 指向已有命令或宏，参数按命令 Schema 校验。标题与图标默认继承命令元数据 |
| Submenu / Group / Separator | 引用子菜单、组织条目和划分区域。仅负责导航与结构；检测循环引用，过滤空组与多余分隔线 |
| Dynamic | 引用注册的条目提供者，根据当前上下文返回带稳定 ID 的菜单项，例如最近文件、创建预设、主题和色板 |
| Slot | 饼盘固定编号的位置，可引用共享入口、打开子盘或留空。一个命令的两个参数组合可以占不同位置 |

#### 一条命令，三个入口

以下为用户配置示例。`user:align-bottom` 复用第 4.6 节的底对齐命令。菜单栏和右键菜单可各自调整它的显示位置，饼状菜单把它固定在下方。`user:paint-red` 和 `user:paint-blue` 用参数复用同一个着色命令。

~~~json
{
  "menuEntries": [
    { "id": "user:align-bottom", "command": "prg:layout.align-bottom" },
    { "id": "user:paint-red", "command": "prg:graph.node.set-color", "args": { "color": "#ff6b6b" }, "title": "红色" },
    { "id": "user:paint-blue", "command": "prg:graph.node.set-color", "args": { "color": "#4080ff" }, "title": "蓝色" }
  ],
  "menus": [
    {
      "id": "user:layout-bar",
      "surface": "bar",
      "location": "prg:workbench.menubar",
      "title": "布局",
      "items": [{ "entry": "user:align-bottom" }]
    },
    {
      "id": "user:selection-popup",
      "surface": "context",
      "location": "prg:canvas.context",
      "when": "prg:selection.count > 0",
      "items": [
        { "entry": "user:align-bottom" },
        { "id": "user:colors", "kind": "group", "layout": "row", "items": [
          { "entry": "user:paint-red" },
          { "entry": "user:paint-blue" }
        ] }
      ]
    },
    {
      "id": "user:quick-edit",
      "surface": "pie",
      "slotCount": 8,
      "slots": { "0": "user:paint-red", "2": "user:paint-blue", "4": "user:align-bottom" }
    }
  ],
  "keybindings": [
    { "key": "q", "trigger": "continuous", "command": "prg:menu.open", "args": { "menu": "user:quick-edit" }, "when": "prg:editor.focus && !prg:input.composing" }
  ]
}
~~~

`prg:menu.open` 管理打开、捕获和关闭。选中底对齐时三个入口最终执行的都是 `prg:layout.align-bottom`。通过点击打开饼盘时使用点击确认模式。按住打开时将持续动作的释放交给菜单会话。只有具备明确单次执行语义的命令才能作为普通点击项；持续命令可声明专用的切换命令或配对的开始、结束动作。

#### 打开时的上下文与执行条件

1. 为每次打开建立 MenuSession，记录调用窗口、编辑器、文档、原选区 ID、命中对象或端口、屏幕与世界坐标、资源和触发来源。区分“对右击对象操作”和“对当前选区操作”，入口声明 `target: hit / selection / resource`。右击空白处的粘贴或创建使用打开时的世界坐标，菜单栏与键盘入口缺少指针时使用命令声明的定位策略。
2. `when` 控制入口是否显示，Command 的 `enablement` 与权限决定是否可执行。入口可附加更严格的条件。命令提供的选中状态用于复选项和单选组，例如网格开关、当前工具或 LOD 策略。触发后根据实际状态刷新勾选。快捷键提示按当前上下文与参数查询有效绑定，包括 `2 2` 等序列。
3. 菜单取得焦点后仍使用调用方上下文。打开期间订阅相关能力、状态和注册版本，动态条目请求可取消，迟到结果按会话 ID 丢弃。执行前复核原目标、参数和权限。文档关闭、目标删除或贡献卸载时取消失效动作，禁止把命令转发到后来激活的标签页。
4. 点击、键盘确认和饼盘松开共用一次性确认入口。先锁定目标和参数，关闭菜单并释放捕获，再分派命令。按命令自身语义记录事务，打开或取消菜单不生成历史。执行失败由原生工作台提示。

#### 渲染边界与 MyGo Native UI 实现

**图标规范**　Mygo Native UI 中所有支持图标的位置都必须配上与功能对应的图标，统一使用 `github.com/Cyenoch/mygoicons/lucide`。覆盖所有菜单（含主菜单、右键菜单、各级子菜单及每个菜单项）、设置页的每个分类和每个设置项，以及工具栏按钮、Quick Access 命令、标签页和对话框操作按钮等。同一功能在不同入口复用同一图标。

菜单视图归属 `internal/workbench/menus`。每个窗口拥有自己的菜单会话和浮层宿主。工作台将解析后的菜单模型转换为 MyGo 菜单项或原生控件树，扩展只贡献描述和命令。菜单栏占用窗口布局或使用系统菜单栏，两个弹出式菜单位于窗口内容上方，均独立于 StageViewport。下图是应用组件分工。

~~~text
MyGo Window
├── MenuBar                     系统菜单栏或窗口菜单栏
├── Workbench
│   ├── Tabs / Sidebar / Inspector
│   └── StageViewport
│       ├── StageCanvas         图形、连线、选区和舞台预览
│       └── ActiveTextEditor    原生文本编辑控件
└── MenuOverlayHost             窗口级 Native UI 层
    ├── ContextMenuView         列表、按钮组、网格和子菜单
    └── PieMenuView             径向布局的按钮、图标和标签
~~~

1. **菜单栏**由 `mygo.NewMenu` 和 `mygo.MenuItem` 构造。macOS 通过 `App.SetMenu` 绑定应用菜单并跟随活动窗口更新；Windows、Linux 通过 `Window.SetMenu` 绑定窗口菜单。菜单打开时刷新标题、可用性和勾选状态。平台保留项遵守系统角色，业务项回调仅分派 Command。原生加速键和应用输入路由为同一绑定指定唯一执行方。
2. **右键菜单**的普通列表和子菜单优先用 MyGo 窗口内菜单（`ui.PopoverMenus`）。含横排、网格或色板时，整棵菜单使用同一窗口级原生浮层，以按钮、图标、文本、行列容器和滚动容器布局。指针位置或键盘焦点矩形作为锚点，按可用空间翻转、平移或限制高度。普通 `ui.Popover` 关闭时可能透传外部点击，自定义浮层需在菜单会话内消费关闭手势，包括配对的释放事件。
3. **饼状菜单**由窗口级原生浮层中的一组 `ui.Button` 组成。每个按钮承载图标、短标签和可访问名称，按圆周定位。高亮、禁用、透明度与缩放由 Signal 和原生过渡驱动。方向命中由菜单会话计算，整个扇区都能选中对应按钮。设置页复用同一径向布局，预览模式只编辑槽位。

菜单位置和尺寸统一使用窗口逻辑坐标（DIP），只在打开时另外记录画布操作所需的世界坐标。相机缩放和移动不改变菜单大小、朝向或命中。对 N 个槽位，默认第 i 项角度为 `θ = 2πi/N − π/2`，按钮中心为 `center + radius × (cos θ, sin θ)`。减去按钮半尺寸得到布局原点。靠近窗口边缘时将可视圆心整体移入安全区，按住模式仍按相对原始按下点的位移判断方向；点击模式按显示位置命中。空间过小时改用同一组命令的可滚动原生列表。

菜单会话先于画布接收输入。打开时冻结调用目标、清空冲突序列，关闭时释放捕获和订阅，恢复仍有效的原焦点。菜单悬停、切换高亮和展开子盘只更新原生菜单状态。舞台静止时复用其已有场景；若命令修改图数据，则由事务正常触发舞台更新。窗口合成帧与舞台绘制指令生成分别计数。

#### 三种视图的独立规则

| 视图 | 自定义内容 | 交互约束 |
|---|---|---|
| 菜单栏 | 顶级菜单、嵌套子菜单、分组、顺序、快捷键提示、最近文件等动态列表 | 映射为 MyGo 原生菜单或原生控件，遵守平台菜单角色；系统快捷键与应用路由只分派一次 |
| 右键菜单 | 画布空白、命中对象、选区、端口、标签页等位置；列表、横排、网格列数与色板 | 第 4.5 节先裁决右击连接与拖动，仅未消费的上下文请求打开菜单。支持键盘呼出，按焦点对象定位 |
| 饼状菜单 | 多个独立饼盘、名称、启用条件、触发器、扇区数、半径、中心死区、方向和子盘 | 沿用最多 32 项，默认从正上方顺时针编号。隐藏、不可用或缺失项保留原槽位，其余方向固定 |

饼盘按下时锁定触发键或鼠标按钮，使用打开时的指针作为方向原点。移出中心死区后按角度选择最近槽位，边界加迟滞避免闪烁。只有释放同一触发键或按钮才确认。中心、空槽、禁用项、Esc、失焦和丢失捕获均取消。菜单打开期间暂停冲突的画布动作和按键序列。滚轮等没有释放事件的触发器只能用显式确认模式。子盘切换只改变导航层级，最后一次确认才执行命令。

#### 原生自定义界面与持久化

- 设置页提供「菜单栏」「右键菜单」「饼状菜单」三个视图，左侧搜索命令、宏和动态提供者，中间拖放树或径向预览，右侧编辑参数、图标、标题、条件和目标。支持添加、复制、隐藏、移动、单项重置、整盘重置及导入导出。复制可选共享引用或新建独立入口。
- 用户可预览空白、多选、只读和扩展缺失等上下文，查看菜单项来源、禁用原因和实际命令参数。对动态色板，提供者返回不同颜色参数的命令项；对最近文件，返回带 URI 参数的打开命令。提供者只生成描述，宿主负责原生绘制和执行。
- 内置和扩展通过稳定挂载点贡献条目，支持 `before`、`after` 和分组排序。用户配置档按挂载点、父级和入口 ID 保存插入、移动、隐藏、覆盖及槽位差异。隐藏记录跨升级保留，新增默认项可合入。扩展停用时移除运行时贡献，保留用户布局；重新安装后恢复位置。更新时检测重复 ID、排序环、无效参数和越界槽位，校验失败保留上一份有效配置。

<a id="motion"></a>

## 5. Motion Engine 与帧调度

### 5.1 平滑缩放与锚点

滚轮缩放在对数倍率上使用临界阻尼解析积分，以单调时钟推进。新输入重定向目标并延续速度。每帧用 `camera = anchorWorld - (cursor - center) / zoom` 保持鼠标锚点，下一次输入重新取锚。拖动和触控板捏合直接跟手。聚焦、布局及远程预览可中断、可调速，支持减少动画。空闲停止请求帧，恢复时处理过长时间间隔。

相机记录当前位置、目标位置、对数倍率和各自速度。令 `x = ln(zoom)`，每个滚轮刻度将目标增加 `ln(倍率步长)`，因此 25% → 50% 和 100% → 200% 的感知跨度相同。目标固定的时间段内满足 `x'' + 2ωx' + ω²(x − target) = 0`。

~~~go
func StepSpring(value, velocity, target, omega, dt float64) (float64, float64) {
    offset := value - target
    decay := math.Exp(-omega * dt)
    temp := (velocity + omega*offset) * dt
    return target + (offset+temp)*decay, (velocity-omega*temp)*decay
}
~~~

`dt` 以秒计，`omega` 为正数。若以静止起步达到 95% 位移的时间作为配置，取 `omega ≈ 4.744 / responseSeconds`。输入瞬间记录 `anchorWorld = camera + (cursor - center) / zoom`。倍率限制在有效范围，再求相机位置，避免额外的位置平滑破坏锚点。到达误差阈值后吸附目标并停止请求帧。

### 5.2 按操作选择运动模型

| 操作 | 反馈方式 | 中断方式 |
|---|---|---|
| 节点拖动、画布拖动 | 当前输入直接更新预览 | 释放或取消 |
| 触控板平移、捏合 | 使用连续增量和系统手势阶段 | 新手势接管，避免叠加系统惯性 |
| 滚轮缩放 | 临界阻尼 | 反向滚动立即重定向 |
| 定位节点、适配全图 | 平移与对数倍率联合插值 | 用户操作从当前画面接管 |
| 自动布局 | 提交最终几何，展示位置逐帧过渡 | 命中使用展示位置，编辑时结束过渡并对齐模型 |
| 创建、删除、悬浮 | 短时透明度、尺寸或颜色变化 | 删除的视觉残影退出命中测试 |
| 面板展开 | MyGo 原生过渡 | 响应减少动画偏好 |

~~~json
{
  "prg:motion.enabled": true,
  "prg:motion.reduce-motion": false,
  "prg:camera.zoom.model": "prg:motion.critical-spring",
  "prg:camera.zoom.response-seconds": 0.12,
  "prg:camera.zoom.step": 1.15,
  "prg:camera.pan.inertia": true,
  "prg:camera.pan.friction": 12,
  "prg:camera.focus.duration-ms": 280,
  "prg:camera.focus.easing": "prg:easing.ease-out-cubic",
  "prg:animation.node.create.duration-ms": 120,
  "prg:animation.node.delete.duration-ms": 100,
  "prg:animation.layout.duration-ms": 320
}
~~~

### 5.3 帧调度与预算

~~~mermaid
flowchart TD
    Dirty[输入或数据变化] --> Request[请求下一显示帧]
    Request --> Sample[采样最新输入] --> Motion[推进交互与动画]
    Motion --> Cull[查询可见集] --> Draw[生成并提交绘制]
    Draw --> Active{仍有动画或变化？}
    Active -->|是| Request
    Active -->|否| Idle[空闲]
    Idle --> Dirty
~~~

| CPU 项目 | 初始预算 |
|---|---:|
| 输入与交互 | 0.15 ms |
| 相机与动画 | 0.10 ms |
| 空间查询 | 0.25 ms |
| 裁剪与 LOD | 0.25 ms |
| 绘制数据准备 | 0.70 ms |
| 绘制指令生成 | 0.80 ms |
| MyGo UI 更新与提交 | 0.65 ms |
| 合计 | 2.90 ms |

应用热路径以稳态接近 0 B/frame 为目标，复用查询、路径与绘制缓冲区。用 Go benchmark、pprof、trace 检查分配与调度，结合平台工具测量 GPU、帧排队和实际呈现。后台文件、图像解码、布局和网络任务通过快照和增量结果与 UI 交接。

### 5.4 原型验收

1. 在固定硬件、Windows、2560×1440、240 Hz 下记录驱动、DPI、MyGo 版本及 GPU 后端。先测空窗口真实呈现，再分别测矩形、中文混排、曲线、完整视口。核实 MyGo 帧请求、批处理和缓存 API 的实际能力。
2. 生成 100、1,000、10,000、100,000 节点及两倍连线。测试常规视口与全图可见、连续缩放、急停反向、批量拖动、后台保存。百万节点用于容量探索。每项 60 秒，重复三轮。
3. 对同一场景分别报告关闭和启用 LOD 的结果。关闭 LOD 的全细节标准为 240 Hz（4.167 ms/帧），参考预算为 CPU P95 ≤ 3 ms、P99 ≤ 4 ms，GPU P95 ≤ 3.5 ms，错过刷新周期比例 < 1%。启用 LOD 的及格线为 120 Hz（8.333 ms/帧）。两种模式均记录策略、可见对象数、长帧、输入延迟、分配、GC 和内存。CPU 与 GPU 分开计时。单独标明框架回调与实际呈现的测量范围。百万节点全图另列极限结果。
4. 验证不同帧率下缩放轨迹、鼠标锚点误差、IME 候选框定位和文字度量。若空窗口或绘制上限未达标，先定位调度、提交或 GPU 瓶颈，评估 MyGo 原生接口改进成本，再决定扩大开发范围。

测试报告同时记录总量、实际可见数、文字字符数、LOD 分布、最慢帧和输入到呈现的延迟。增加千节点同时拖动、高回报率手绘、中文密集区、后台布局和扩展计算测试。Windows 基线完成后在 macOS 与 Linux 复测平台差异。

<a id="format"></a>

## 6. PRG 文件与 JSON 通信协议

### 6.1 格式边界

`.prg` 使用 IANA 注册媒体类型 [application/vnd.project-graph](https://www.iana.org/assignments/media-types/application/vnd.project-graph)，用于系统文件关联、HTTP Content-Type、导入导出与资源识别。格式版本写入清单。发布前核对注册记录的格式约束，并用新旧样本验证分派。

| 边界 | 首选格式 | 理由 |
|---|---|---|
| PRG 快照 | ZIP 容器，UTF-8 JSON + Deflate | 可检查、便于第三方实现，扩展字段可原样保留 |
| 设置、快捷键、扩展清单 | JSON + Schema | 可手写、可校验、可提供补全 |
| 协作扩展与独立后端（M10） | HTTP + WebSocket JSON，附件传二进制 | 沿用 master 的房间协议，详见第 9 节 |
| WASM 宿主通信 | UTF-8 JSON | 批量传递查询结果和绘制描述，减少跨运行时调用 |

PRG 内含 `manifest.json`、`graph/*.json`、`metadata.json`、`assets/`、`extensions/` 和可选 `preview.png`。JSON 使用 Deflate，已压缩媒体使用 Store。清单记录格式版本、稳定文档 ID 和扩展数据版本。大型文件按基准结果决定分块。保存使用一致快照，完成后只确认该 revision，保留保存期间产生的后续修改。

### 6.2 归档与样例

~~~text
example.prg
├── manifest.json
├── graph/
│   ├── nodes.json
│   ├── edges.json
│   ├── sections.json
│   └── styles.json
├── metadata.json
├── assets/
│   ├── diagram.png
│   └── recording.mp4
├── extensions/
│   └── kanban.json
└── preview.png
~~~

`manifest.json` 示例，首版原生格式版本暂定为 1。

~~~json
{
  "format": "project-graph",
  "version": 1,
  "documentId": "019b3120-8ab2-7001-8843-b8370bd4d4cb",
  "createdAt": "2026-12-19T10:00:00Z",
  "updatedAt": "2026-12-19T12:00:00Z",
  "entry": "graph/",
  "extensions": { "kanban": 1 }
}
~~~

`graph/nodes.json` 中内置类型和扩展类型使用相同外层字段。`bounds` 顺序为世界坐标 x、y、宽、高。

~~~json
[
  {
    "id": "n42",
    "type": "prg:node.text",
    "version": 1,
    "bounds": [120, 300, 180, 48],
    "style": "style-003",
    "properties": { "text": "Project Graph" }
  },
  {
    "id": "n43",
    "type": "kanban:task",
    "version": 1,
    "bounds": [500, 300, 220, 80],
    "properties": { "text": "设计扩展 API", "completed": false, "priority": 3 }
  }
]
~~~

### 6.3 保存、迁移与恢复

JSON、SVG、Markdown 使用 Deflate，PNG、JPEG、WebP、MP3、MP4 等已压缩附件使用 ZIP Store。以每块 4,096 个节点作为大型文档分块实验起点，比较峰值内存、首次显示时间和保存耗时。未知属性保留原始 JSON。先创建 ID 索引，再解析端点和容器引用，校验成功后发布文档。

新格式独立定义版本识别规则。旧版导入列为待确认范围，若需要则根据格式说明和样例独立编写只读导入器。打开不支持的版本时保留源文件并报告原因，禁止自动覆盖。验证未知扩展字段、附件、跨对象引用和异常中断后的恢复。

保存、自动保存和另存为按目标资源序列化，防止旧快照晚到覆盖较新内容。记录开始保存的 revision，写入失败继续保留 dirty 状态，成功后仅确认对应版本。打开恢复副本前显示来源、时间与版本。

### 6.4 消息版本

宿主与扩展之间的 JSON 消息使用 `type`、`version` 和 `payload`。`type` 使用命名空间标识符，例如 `prg:document.changed`。按类型和版本校验负载，新增可选字段保持向后兼容。扩展自行适配对外协议，宿主消息格式不约束服务器的网络报文。

<a id="uri"></a>

## 7. URI 与虚拟文件系统

### 7.1 解析与身份

URI 由统一值类型解析。资源身份由对应 Provider 规范化，覆盖 Windows 盘符、UNC、Unicode、百分号编码、路径大小写和账户隔离。保留有资源语义的查询参数，定位片段如 `#node=n42` 仅用于导航。协议别名在解析阶段归一化，避免重复打开同一文档。

| URI 示例 | 提供者语义 |
|---|---|
| `file:///C:/graphs/example.prg` | 本地文件，临时文件写入后原子替换 |
| `draft:///doc-id` | 持久草稿，重启恢复，另存成功后再切换资源 |
| `untitled:///doc-id`、`memory:///example.prg` | 未命名文档、内存文件 |
| `webdav://nas/a.prg`、`webdavs://nas/a.prg` | WebDAV HTTP / HTTPS，别名 `dav`、`davs` |
| `sftp://server/home/user/a.prg` | SFTP，`ssh` 作为 SFTP 别名 |
| `ftp://server/a.prg`、`ftps://server/a.prg` | FTP、FTP over TLS，连接配置声明 TLS 模式 |
| `collab:room-id` | M10 扩展注册的房间资源，加入前临时使用邀请码 |
| `asset://doc-id/image-id`、`extension://kanban/icon.svg` | 文档附件、扩展资源 |
| `graphif://settings/prg:render.lod.policy` | 应用内导航，打开指定设置项 |

基于 Go `net/url` 封装不可变 URI，只提供 Scheme、Authority、Path、Query、Fragment、WithFragment、String 等语法操作。Provider 声明协议和别名，注册表按键分派。Resource Service 将规范化、比较、显示名、父级、路径拼接和相对引用交给 Provider；无层级的资源可不提供目录能力。只有本地 Provider 执行系统路径转换。

~~~text
file:///C:/project/example.prg#node=n42
davs://company-nas/architecture.prg
ssh://development-server/home/dev/notes.prg
collab:room-id#node=n42
~~~

### 7.2 FileSystemProvider

FileSystemProvider 提供 stat、流式读取、写入、目录枚举，按能力声明监听、重命名、条件写入和随机访问。远程连接配置引用系统凭据库，URI、日志和最近文件中只存非敏感标识。远程写入优先使用 ETag 或版本条件。缺少可靠条件写入时明确标记覆盖风险，发现冲突保留本地副本并提供比较或另存。

~~~go
type FileSystemProvider interface {
    Capabilities(ctx context.Context, uri URI) (FileSystemCapabilities, error)
    Stat(ctx context.Context, uri URI) (FileInfo, error)
    Open(ctx context.Context, uri URI) (io.ReadCloser, error)
    Write(ctx context.Context, uri URI, data io.Reader, options WriteOptions) (FileInfo, error)
}

type DirectoryProvider interface {
    ReadDir(ctx context.Context, uri URI) ([]DirEntry, error)
}

type WatchProvider interface {
    Watch(ctx context.Context, uri URI) (<-chan FileEvent, error)
}

type RenameProvider interface {
    Rename(ctx context.Context, from, to URI) error
}

type DeleteProvider interface {
    Delete(ctx context.Context, uri URI) error
}
~~~

| 能力 | 工作台行为 |
|---|---|
| Read、Write | 只读时开放浏览、复制和另存 |
| Directory、Rename、Delete | 按资源能力显示目录与管理操作 |
| Watch | 订阅变化，缺失时在重新聚焦或按间隔检查 |
| ConditionalWrite、AtomicReplace | 区分拒绝过期写入与避免半文件可见两种保证 |
| RandomAccess、OfflineCache | ZIP 按需读取或先缓存到本地再打开 |
| CaseSensitive | 决定规范资源键的路径比较规则 |

### 7.3 动态能力与变更通知

能力集合以 Identifier 为键，允许扩展注册自己的契约。Provider 声明实现上限，当前资源、账户权限和会话状态决定实际可用集合。服务订阅能力变化并使相关菜单、快捷键、工具和缓存失效。调用方仍需处理执行期间权限改变的错误。

例如，两个资源由同一个 Provider 提供，其中一个只读。只有可写目标提供 `prg:resource.write`；两个会话都可以提供 `prg:document.save-as`。通用文件操作通过 Resource Service 执行，文档操作通过 Document Service 执行。

### 7.4 连接注册表与跨源操作

~~~json
{
  "id": "company-nas",
  "name": "公司 NAS",
  "scheme": "webdavs",
  "host": "nas.example.com",
  "port": 443,
  "username": "zty",
  "root": "/projects",
  "credentialRef": "system-keychain:company-nas"
}
~~~

`webdavs://company-nas/architecture.prg` 按已注册连接解析。最近工程保留别名，缓存键包含实际账户、服务器和根路径。区分连接配置与普通主机名，出现歧义时展示最终目标。FTP 显式和隐式 TLS 模式由 FTPS 连接配置选择。

应用统一调用 `fs.Open(ctx, uri)`、`documents.Open(ctx, uri)` 和 `documents.SaveAs(ctx, id, target)`。草稿转本地、本地上传 WebDAV、SFTP 下载和 FTP 转 WebDAV 使用同一流式复制流程。取消时清理本次临时目标，保留源文档及其绑定。

<a id="documents"></a>

## 8. 文档会话与多视图

DocumentProvider 按 URI 打开会话，统一快照、变更订阅、能力、刷新和关闭。普通文件会话调用文件系统，扩展会话自行定义如何获取初始状态和接收后续变化。跨 Provider 另存时先获取一致快照，目标写入成功后再更新文档绑定。切换视图保持相机、焦点和选区独立。

~~~mermaid
flowchart TD
    URI[URI] --> Resolver[Document Resolver]
    Resolver --> File[文件会话]
    Resolver --> Plugin[扩展文档会话]
    File --> FS[文件系统注册表]
    FS --> Local[本地与草稿]
    FS --> Remote[WebDAV、SFTP、FTP]
    Plugin --> Snapshot[初始快照]
    Plugin --> Stream[外部变化]
    File --> Doc[共享 Document]
    Plugin --> Doc
    Doc --> A[视图 A：局部编辑]
    Doc --> B[视图 B：全局概览]
~~~

| 对象 | 管理的数据 | 复用范围 |
|---|---|---|
| Resource | 规范 URI、读写能力、外部版本 | 同一个存储目标 |
| Document | 图数据、持久 ID、历史、revision、待保存修改 | 同一打开会话 |
| Editor | 相机、选择集、工具、焦点 | 单个可见视图 |

~~~go
type DocumentProvider interface {
    Open(ctx context.Context, uri URI, options OpenOptions) (DocumentSession, error)
}

type DocumentSession interface {
    Snapshot() DocumentSnapshot
    Capabilities() DocumentCapabilities
    Submit(ctx context.Context, changes ChangeSet) error
    Changes() <-chan RemoteChange
    Flush(ctx context.Context) error
    Close() error
}
~~~

同一资源并发打开时共享加载过程，带不同定位片段的请求在各自视图执行跳转。打开具有变更流的资源时先缓冲快照版本之后的变化，防止快照加载期间漏掉操作。

| 情况 | Flush 成功条件 | 界面状态 |
|---|---|---|
| 本地或远程文件 | 对应快照已写入目标 | 已修改、正在保存、已保存、远程冲突 |
| 草稿 | 本地恢复数据持久化 | 草稿已保存、待另存 |
| 扩展文档 | 按会话声明的能力和刷新语义确定 | 由会话发布状态和可用操作 |

<a id="collab"></a>

## 9. 多人协作扩展（最后阶段 M10）

### 9.1 实施边界与依据

**M0～M9 独立完成并验收单人编辑器、存储、扩展平台和性能。M10 才实现协作客户端扩展、后端适配或重写及联调。** 编辑器可在完全未安装协作扩展、未配置协作服务器的环境运行。第 9 节描述功能归属，执行顺序以第 12 节为准。

沿用 `master`（基线 `f4256071`）的前后端分工。参照该提交下 `app/src/core/service/collaboration/` 的 `CollabApi.ts`、`CollabTransport.ts`、`CollabProtocol.ts`、`CollaborationService.tsx` 和 `stageMap.ts`，以及 `FileSystemProviderCollab.tsx`、`GlobalMenu.tsx` 和 `CollaborationWindow.tsx` 的用户行为。独立编写原生扩展，通过公开 SDK 接入。

基线仓库可核对的依据是客户端契约。M10 先用实际服务验证接口、权限、差量兼容性及断线后的房间保留语义。沿用现有后端或独立重写后端均可。重写时保持房间、邀请码、账号与会话、版本差量和附件的职责边界，单独部署并用同一套契约样例验收。

### 9.2 前后端分工

~~~mermaid
flowchart LR
    subgraph Native[MyGo 原生编辑器]
        Host[通用文档、事务、命令和绘制 API]
        SDK[扩展宿主与通用网络能力]
        Host <--> SDK
    end
    subgraph Extension[可选 collab 扩展]
        UI[房间命令、原生面板与光标层]
        Session[会话、版本与舞台映射]
        UI <--> Session
    end
    SDK <--> UI
    SDK <--> Session
    Session <-->|HTTP| API[独立后端：房间与附件]
    Session <-->|WebSocket| WS[独立后端：版本校验与实时广播]
~~~

| 归属 | 职责 |
|---|---|
| 通用宿主 | 资源注册、快照、事务、变更订阅、声明式原生 UI、绘制层与授权的异步网络接口。M10 按需要补齐通用 HTTP、WebSocket 和二进制流能力 |
| `collab` 扩展 | 注册 `collab:` 文档提供者、命令、上下文、菜单、成员面板和远程光标。负责房间连接、协议转换、权限映射、差量生成、附件传输和错误提示 |
| 独立后端 | 校验登录与房间权限，管理邀请码、成员、在线连接、权威舞台版本和附件，接受或拒绝修改并广播结果 |

核心禁止导入协作包、识别房间协议或为协作保留特殊启动路径。扩展使用与第三方相同的 WASM 和 MyGo 原生声明式界面机制。卸载时关闭连接与心跳、取消传输、移除注册项、清除光标及在线状态。存在未确认修改时先提供另存或取消关闭的选择。

### 9.3 房间、身份与附件

| 操作 | master 客户端契约 |
|---|---|
| 创建 | `POST /api/collab/rooms`，上传 stage、tags、references，返回 roomId、inviteCode、version、初始内容与成员 |
| 加入 | `POST /api/collab/rooms/join`，提交 inviteCode，取得房间及本人角色 |
| 附件 | `GET /api/collab/rooms/{roomId}/attachments` 获取清单；在该路径追加附件 ID 后用 PUT 上传、GET 下载，保留 Content-Type |
| 实时流 | `/ws` 完成 auth、auth_ok、join、joined，定期 ping/pong；处理 op、reject、presence、cursor、cursor_chat、attachment、error |

HTTP 沿用账号认证。`owner`、`editor`、`viewer` 按房间成员管理；在线连接以 sessionId 区分，同账号多端各自显示。服务端执行写权限校验，扩展将角色映射到文档可写性和命令可用性。

加入时把临时 `collab:<inviteCode>` 解析为 `collab:<roomId>`，资源规范键还需隔离服务实例和账号。初始内容由 `joined` 注入，保存到本地使用「另存为」生成 JSON + Deflate 的 PRG 副本。进入房间时同步附件清单，提交引用新附件的变化前先上传，收到附件事件后按需下载。

### 9.4 舞台差量与版本冲突

~~~mermaid
sequenceDiagram
    participant A as 客户端扩展 A
    participant S as 房间后端
    participant B as 客户端扩展 B
    A->>S: HTTP 创建或凭邀请码加入
    A->>S: WebSocket auth
    S-->>A: auth_ok
    A->>S: join(roomId)
    S-->>A: joined(version, stage, members, presences)
    A->>S: op(baseVersion, delta, opId)
    alt 接受
        S-->>A: op(version, delta, opId) 确认
        S-->>B: op(version, delta, opId) 广播
    else 版本冲突或拒绝
        S-->>A: reject(serverVersion, reason, 可选快照)
    end
~~~

1. 扩展将公开文档快照转换为 `StageMapDoc`。`objects` 按 UUID 索引，`order` 保存顺序，内部引用使用 `{ "$u": "uuid" }`。校验新模型与原协议的对象字段、引用和未知类型往返；协议适配限定在扩展内。
2. 保存已确认的舞台和版本。提交后对比当前舞台计算与 `jsondiffpatch` 兼容的 JSON 差量。同一会话最多一个在途 op，后续修改标为 dirty，确认后再计算下一份差量。
3. 仅通过在途 opId 识别本端确认。同账号其他设备的操作按远端变化处理。接收端更新已确认快照并以外部来源应用事务，避免回发。差量计算与网络收发脱离绘制热路径。
4. 收到 reject 且附有快照时按服务端版本恢复并提示冲突。缺少快照、差量无法应用或断线时显示状态并提供重新加入。覆盖未确认修改前保留可另存副本。离线自动合并、CRDT 和跨用户补偿撤销不作为当前协议的验收要求。
5. `presence`、`cursor` 和 `cursor_chat` 按连接维护，限频发送世界坐标与聊天内容，离开时清理。绘制由扩展覆盖层在本地刷新，网络频率独立于 240 Hz 呈现。

### 9.5 最终联调验收

用两个账号和同账号的第二个会话验证建房、邀请码加入、只读限制、操作确认、并发拒绝、附件、在线成员、光标聊天、断线重新加入与另存。核对服务端版本及两端对象、顺序和引用一致。禁用扩展后重新执行单人编辑回归，确认无协作连接、残留菜单或房间依赖。

<a id="extensions"></a>

## 10. 扩展贡献点与运行时

- 内置模块通过 Go 接口注册。外部扩展初选 WASM + wazero，原型验证启动成本、取消、内存上限和批量调用。宿主根据声明构建 MyGo 控件，扩展提交可缓存绘制描述。卸载时释放命令、订阅、任务及缓存，缺失类型显示占位并保留原始字段。

### 10.1 Contribution Points

| 清单字段 | 可注册内容 |
|---|---|
| objectTypes、capabilities、propertyEditors | 类型继承、能力与原生属性编辑器 |
| creationPresets、gestureBindings | 创建预设、手势命令、按住键和端口条件 |
| renderers、renderPasses、lodPolicies、edgeRouters | 节点绘制、附加层、细节策略与连线算法 |
| tools、commands、keybindings | 交互工具、命令与快捷键 |
| menus、menuEntries、menuProviders | 菜单定义与挂载、可复用命令入口、动态条目提供者 |
| views、configuration、themes、animations | 原生面板、设置项、主题和动画策略 |
| layouts、quickAccess | 自动布局和快速访问提供者 |
| fileSystems、documentProviders | 资源协议与文档会话 |
| importers、exporters | 文件导入与导出 |

### 10.2 扩展清单示例

~~~json
{
  "id": "mindmap",
  "name": "Mind Map",
  "version": "1.0.0",
  "engine": "^1.0.0",
  "entry": "extension.wasm",
  "activationEvents": [
    { "event": "prg:activation.command", "id": "mindmap:layout.tree" },
    { "event": "prg:activation.object-type", "id": "mindmap:topic" }
  ],
  "contributes": {
    "commands": [{ "id": "mindmap:layout.tree", "title": "思维导图布局" }],
    "keybindings": [{
      "command": "mindmap:layout.tree",
      "key": "ctrl+alt+m",
      "when": "prg:editor.focus && prg:selection.count > 0 && !prg:document.read-only"
    }],
    "objectTypes": [{ "id": "mindmap:topic", "parent": "prg:node.text", "version": 1 }],
    "lodPolicies": [{ "id": "mindmap:lod.semantic" }],
    "configuration": {
      "mindmap:spacing": { "type": "number", "default": 80, "minimum": 10 }
    }
  }
}
~~~

### 10.3 原生面板与宿主 API

~~~json
{
  "type": "panel",
  "title": "树形布局",
  "children": [
    { "type": "numberInput", "id": "spacing", "label": "节点间距", "value": 80 },
    { "type": "select", "id": "direction", "options": ["向右", "向下"] },
    { "type": "button", "label": "应用布局", "command": "mindmap:layout.tree" }
  ]
}
~~~

控件 ID 在面板内局部生效。宿主创建 MyGo 控件并接管字体、主题、焦点、语言和 DPI。提交时收集字段值并验证命令参数。扩展节点提供数据 Schema、属性面板、绘制描述、命中区域和端口。

| 能力 | 内置 Go 模块 | WASM 扩展 |
|---|---|---|
| 类型与命令 | Go 接口注册 | 清单注册，按需激活 |
| UI | MyGo 原生控件 | 宿主解析控件描述并构建原生视图 |
| 渲染与 LOD | 已解析的 Go 策略 | 批量计算、规则或可缓存的绘制描述 |
| 图数据 | 只读视图与事务 | 批量查询快照与事务请求 |
| 后台任务 | 可取消的 Go 任务 | 限时、限内存的隔离任务 |
| 文件访问 | 平台资源服务 | 通过授权的 URI 能力访问 |

SDK 按 graph、transaction、selection、camera、commands、events、ui、drawing、storage、assets、tasks 分组。优先交付一个可运行的 SDK 和示例，再验证 Rust、TinyGo 等工具链。启动时先读清单，实际使用时激活 WASM。注册失败整体回滚，停用时取消任务与订阅、回收视图和缓存。超时或异常由原生工作台报告，保留文档及内置编辑能力。

<a id="layout"></a>

## 11. 项目目录

新分支根目录直接承载 Go Module。按里程碑创建实际需要的包。

~~~text
mygo-native/                      分支工作树根目录
├── PLAN.md
├── go.mod
├── go.sum
├── cmd/
│   ├── project-graph/            原生应用
│   └── pg/                       无窗口 CLI
├── internal/
│   ├── base/                     identifier、uri、geometry、event、lifecycle
│   ├── platform/                 commands、contextkeys、keybindings、configuration
│   │                             contributions、tasks
│   │   ├── resources/            service、registry、provider、capabilities、identity
│   │   └── documents/            service、registry、provider、session
│   ├── graph/                    model、types、capabilities、spatial、transaction、history
│   ├── editor/                   input、tools、interaction、selection、camera、motion
│   ├── render/                   pipeline、visibility、lod、cache、text、mygo
│   ├── workbench/                windows、workspace、tabs、views、menus、settings、quickaccess
│   └── extension/                runtime、manifest、hostapi
├── builtin/
│   ├── filesystem/               local、draft、memory、webdav、sftp、ftp
│   ├── documentio/               prg、migration
│   ├── objects/                  textnode、imagenode、section、edge、drawing
│   └── presentation/             renderers、lod、layout、themes
├── extensions/collab/            M10 可选客户端扩展，独立清单、WASM、协议适配与原生界面描述
├── services/collab/              M10 选择重写时创建，独立后端入口与部署单元
├── schemas/                      设置、清单、PRG 与宿主消息的 JSON Schema
├── sdk/                          扩展开发接口与示例
├── assets/
├── locales/
├── benchmarks/
└── testdata/
~~~

`cmd` 负责装配依赖和生命周期。`graph` 只依赖基础类型，保持 CLI 与无窗口测试可用。`builtin` 通过公开贡献接口接入，注册入口集中处理依赖顺序。平台能力出现缺口时优先补全可复用的扩展契约。

<a id="milestones"></a>

## 12. 开发顺序与交付门槛

| 阶段 | 实现范围 | 通过条件 |
|---|---|---|
| [M0](benchmarks/M0.md) | 独立分支、空白基线、原生窗口、绘制实验 | 报告实际 240 Hz 调度、中文、曲线吞吐与限制，明确下一步 |
| M1 | Identifier、URI、Registry、Context、Command | 同一命令可从多个入口执行，用模拟时钟验证序列、持续动作、回退与冲突排查 |
| M2 | Graph Engine、类型继承、事务、历史 | 无窗口创建派生节点，批量修改与撤销，定稿 ID、版本与通用变化契约 |
| M3 | 空间索引、Camera、Motion、Render Pipeline | 完成十万节点基准，可切换 LOD，缩放锚点稳定 |
| M4 | 工具、创建预设、手势、文字编辑 | 第 13.6 节的创建手势、连续快捷键、中文候选确认和撤销通过 |
| M5 | JSON + Deflate、本地文件、草稿 | PRG 往返、异常恢复、并发保存和未知字段保留通过 |
| M6 | 工作台、三种菜单自定义、原生设置、主题、标签和多窗口 | 分屏视图状态独立，菜单共用命令入口，通过第 13.7 节基础用例 |
| M7 | WebDAV、SFTP、FTP 与对应别名 | 验证跨源另存、只读、冲突、取消和断线恢复 |
| M8 | WASM、SDK、原生扩展 UI | 外部扩展注册派生节点、LOD、面板和布局命令，停用后可恢复 |
| [M9](benchmarks/M9.md) | 单人版完整验收与性能回归 | 无协作扩展、无协作后端时，存储、对象、渲染替换测试及关闭 LOD 240 Hz、启用 LOD 120 Hz 场景可独立复现 |
| M10（最后） | 多人协作扩展、独立后端适配或重写、联调 | 通过第 9.5 节房间协议与卸载验收，复测协作负载下的帧时间 |

M0 验证绘制与调度，M3 用真实引擎检验，M9 完成单人版全部交付门槛。M0～M9 只依赖通用文档和扩展契约，使用本地测试替身验证。协作专用协议、实现、服务部署和跨端测试统一留到 M10。

<a id="acceptance"></a>

## 13. 端到端验收

### 13.1 通用替换验收

从 M1 开始，每个贡献点随实现交付独立的契约测试。测试入口只装配核心和公开注册接口，在隔离环境中排除被测类别的全部内置包、默认配置与注册副作用。按需通过公开接口提供其他依赖。测试夹具放在核心包之外。

1. 启动空工作台，验证缺少提供者时没有崩溃、隐式导入或写入默认目标。
2. 运行时生成新的合法 ID 或 scheme，注册测试实现。通过正常工作台入口执行操作，检查结果及实际收到调用的实现。
3. 使用不同 ID 提供相同能力，验证行为一致；保留同一个 ID，改变实例能力，验证入口和实际行为随之改变。
4. 停用并重新注册，验证旧处理器、订阅、缓存和后台任务已释放，既有数据可恢复且操作只执行一次。

### 13.2 文件系统与文档会话

移除全部内置文件系统，包括本地与草稿。用测试 Provider 提供全新协议、显示名、规范键、相对引用及可切换的读写权限。通过应用创建工程、编辑、撤销重做、自动保存、另存、关闭并重新打开，核对对象、附件、标题栏、最近文件与资源引用。用不同别名打开同一资源时共享文档。切为只读后原地保存被禁用，仍可另存到可写目标。

用本地测试替身提供快照与变化流，验证通用编辑器可提交、接收外部变化并等待确认。测试中拦截意外的本地文档读写，确认所有操作走已注册的服务。

### 13.3 StageObject 独立验收

移除全部内置舞台对象、对应渲染器和专用编辑器。注册一个直接实现根契约的自定义图形、一个派生类型和一种连接关系，使用独立的非矩形命中、端口与绘制行为。

1. 通过命令面板创建两个对象，检查视口裁剪、绘制、精确点选、框选、拖动取消、调整尺寸、属性编辑和建立连接。
2. 同一类型的两个实例只允许其中一个移动。切换权限后检查选择手柄、快捷键与实际事务结果。验证派生类型继承测量行为并覆盖绘制。
3. 撤销重做并保存重开，核对实例 ID、类型 ID、版本、自定义字段、几何和关系端点。停用扩展后用占位记录再次保存，恢复扩展后仍能编辑且引用完整。
4. 从另一会话重放相同变化，检查结果一致。缺失能力或未知必需变化时明确报告并保留原数据。

### 13.4 其他贡献点与持续检查

| 被替换类别 | 通过条件 |
|---|---|
| 渲染器、绘制层、LOD、路由 | 注入新策略后通过可观察的绘制指令或路径验证生效，切换后缓存及时失效 |
| 工具、布局、动画 | 新工具可开始、取消和提交；布局可撤销；动画可中断且不会重复提交 |
| 命令、菜单、快捷键、快速访问 | 多个入口调用相同处理器，动态条件一致，卸载后入口消失 |
| 视图、属性编辑器、设置与主题 | 声明式控件可编辑新属性，配置作用域和主题切换生效，关闭后释放订阅 |
| 文档格式、导入与导出 | 注册新格式后可通过工作台选择、读写及往返验证，失败时保留原文档 |

持续集成检查核心包的直接与传递依赖，禁止导入 `builtin/`、`extensions/` 和 `services/` 或通过实现类型断言、具体 scheme 与类型 ID 比较绕过公开契约。对文档访问路径检查直接系统文件调用。静态检查与运行时替换测试同时通过才满足该阶段的解耦验收。M9 组合使用全新存储、对象和渲染策略进行回归。

### 13.5 完整产品场景

M9 用 SFTP 打开工程，安装思维导图扩展，创建继承文本节点的 `mindmap:topic`，切换语义 LOD，通过快捷键执行 `mindmap:layout.tree`，动画期间中断并撤销。保存后在缺少扩展的环境打开，确认数据保留，恢复扩展后可继续编辑。M10 再用该工程创建房间，验证另一端凭邀请码加入。

| 验收项 | 可观察结果 |
|---|---|
| 命名与继承 | 重复 ID 或继承环被拒绝，任务节点复用父编辑器且能独立绘制 |
| 配置与命令 | 用户覆盖可追踪，输入法确认候选词时不会误执行图命令 |
| 运动与渲染 | 全细节与自定义策略均有帧间隔、输入延迟和实际可见数量报告 |
| 文件与会话 | 保存中继续编辑仍显示待保存，远程冲突保留双方数据 |
| 扩展生命周期 | 卸载后保留未知节点与附件，重新加载恢复类型和命令且无重复绑定 |
| 协作（仅 M10） | 两端按房间版本同步，冲突可恢复，同账号多端能互相看到修改，卸载后单人功能正常 |
| 原生约束 | 核对应用、面板、详情、扩展和调试视图的实际运行路径，全部由 MyGo Native UI 承载 |

### 13.6 创建与连续输入回归用例

| 输入或配置 | 应观察到的结果 |
|---|---|
| 双击空白、容器内部、标题、已有对象、关系；按住反引号双击 | 只在允许创建处按生效预设创建一次，容器归属正确。绘制、平移、只读和关闭创建时均不误建 |
| 右键单击、右拖到目标、拖动中按下再松开 C、右拖到空白 | 点击与拖动分别使用自己的预设，缩放不改变判定。预览随 C 切换，提交类型等于最终预览；空白目标与边一次撤销 |
| 多源拖动、无效端口、取消、扩展卸载 | 预检失败或中断时没有孤立节点及部分连线。M8 用陌生扩展替换节点和关系预设再次验证 |
| 三次 T、长按 T、快速 WW、长按 W 后失焦 | 三次独立按压只切换一次；自动重复不完成序列；纯键盘模式下 WW 设方向，相机持续动作准确停止 |
| 仅多实体、仅线边、混选时分别输入 22，再输入 T22 | 前三者分别验证底对齐、端点向下和分组执行。有效 T22 独占，条件不成立时可命中 22 后缀 |
| 注册短前缀与长序列，模拟失配、超时、Esc、切换文档和中文输入 | 回退不吞掉新按键，取消不触发短命令，候选不跨文档或 IME 会话 |

### 13.7 菜单回归与替换验收

| 用例 | 通过条件 |
|---|---|
| 原生渲染边界 | 在无 StageCanvas 的工作台测试窗口展示三种菜单，使用测试命令验证点击、键盘与松开确认。检查菜单无舞台绘制依赖 |
| 静止画布上反复开关、悬停与切换子盘 | 视口和图数据未变化时，舞台绘制指令生成次数保持不变；导出图像与缩略图均不含菜单 |
| 高 DPI、窗口四角、窄窗口与相机缩放 | 菜单保持逻辑尺寸，饼盘方向一致、可见项可操作；外部点击关闭后不触发底层选择、创建或连线 |
| 同一底对齐命令从菜单栏、右键、饼盘与 `2 2` 执行 | 相同选区下执行结果一致，每次只分派一次，生成一笔撤销记录 |
| 同一着色命令用不同参数放置多次 | 各自显示正确标题与参数，删除其中一个入口不影响其他入口或快捷键 |
| 右键连接、右拖、空白右击及标签页右击 | 连接和菜单互斥，粘贴位置与命中目标取自原会话，切换标签页不会误操作新文档 |
| 按住饼盘、移入死区、禁用槽位、松开无关键、Esc 与失焦 | 方向稳定，无关键释放不确认，取消路径无命令且无残留捕获 |
| 权限切换、勾选变化、异步条目迟到 | 实时反映可用状态，失效目标与过期回调无法触发操作 |
| M8 用陌生扩展替换菜单项和动态提供者 | 无快捷键命令也可加入三种菜单；卸载无残留，重装恢复顺序和槽位，升级保留用户隐藏与覆盖 |

## 参考

- [MyGo 系统菜单与窗口菜单](https://mygo.run/docs/menus.md) · [原生浮层与焦点](https://mygo.run/docs/ui/overlays.md)
- [MyGo 文档索引](https://mygo.run/llms.txt) · [自定义绘制](https://mygo.run/docs/ui/drawing.md) · [渲染](https://mygo.run/docs/ui/rendering.md) · [输入法与文本编辑](https://mygo.run/docs/ui/text-input-client.md)
- [VS Code Commands](https://code.visualstudio.com/api/extension-guides/command) · [When 条件](https://code.visualstudio.com/api/references/when-clause-contexts) · [虚拟工作区](https://code.visualstudio.com/api/extension-guides/virtual-workspaces)
- [JSON Schema](https://json-schema.org/) · [wazero](https://wazero.io/)
