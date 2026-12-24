# Project Graph 与 master 的功能差异

核对日期为 2026-12-20。基线为 [master · f4256071](https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src)，原生版为 `mygo-native`。按桌面应用的默认装配、菜单、快捷键、设置和实际处理逻辑核对。同一个动作从多个入口触发时只列一次。表中「缺少」表示原生版还没有对应入口或执行逻辑，「部分」表示已有可用的相关操作。

**旧工程兼容性会直接影响打开文件。** 两个版本都使用 `.prg` 后缀。原生版读取 `manifest.json` 和 `graph/` 下的 JSON，直接打开 `master` 使用的 `stage.msgpack` 工程会失败。旧工程导入范围在计划第 6.3 节待定。[原版文件结构][prg] · [当前编解码](builtin/documentio/prg.go) · [格式约定](PLAN.md#format)

## 菜单、设置与工作台

| 功能 | 进度 | 当前可用 | master 还有哪些操作 | 原版依据 |
|---|---|---|---|---|
| 菜单编辑 | 部分 | 左侧搜索和拖入命令，中间调整树形层级，右侧编辑标题、图标、条件和参数。支持独立与共享复制、导入导出、右键分组和饼盘 | 编辑器可插入版本信息、不稳定版本提示、开发者动态菜单和功能开关列表。右键菜单还可放置独立的画笔色板 | [菜单栏工具箱][bar] · [右键模板][popup] |
| 默认菜单 | 部分 | 文件、编辑、图形、视图，最近工程、对象色板和批量建图测试命令 | 默认提供设置、AI、窗口、关于和不稳定版本等菜单。缺少的业务命令见下表，例如选择文本后右键的「文本节点 巧妙操作」 | [预设菜单][defaults] · [文本菜单][smart] |
| 快速设置 | 缺少 | 设置窗口可修改画布和创建选项 | 挑选常用设置并重排到右侧工具栏，直接切换布尔开关、枚举和数值 | [快速设置][quick] · [工具栏][toolbar] |
| 快捷键 | 部分 | 录制应用内按键和连续键，检查冲突，重置绑定，从命令面板搜索当前可用键位 | 在应用失焦时使用系统级全局快捷键，按项启停、录制和注册 | [全局快捷键][keyg] |
| 外观与语言 | 部分 | 跟随系统、深色、浅色、Mocha 和 Latte | 亮暗主题分别指定、扩展主题浏览、Park、Macaron、Morandi、深蓝、Frappé 和 Macchiato 配色，独立 UI 缩放，英文、繁体中文和印尼文等语言切换 | [主题][themes] · [设置定义][settings] · [语言包][locales] |
| 声音与特效 | 部分 | 缩放、布局和控件过渡，可全局减少动画 | 按事件设置连接、切割、吸附、分组等音效文件，逐项调整特效 | [音效][sounds] · [特效][effects] |
| 标签与子窗口 | 部分 | 同一文档左右分屏，各自维护视角和选区，可新开窗口 | 标签向下拆分、浮动与重新停靠，为不同工具指定打开方式 | [标签右键][tab] · [子窗口设置][modes] |
| 窗口与演示 | 部分 | 系统窗口材质、演示配置档 | 切换全屏和迷你窗口，调整窗口透明度与鼠标穿透，课堂模式、内容隐私遮罩、潜行模式的范围与反向遮罩 | [窗口命令][windows] · [显示选项][settings] |
| 引导与帮助 | 部分 | 快速访问支持 `?` 帮助 | 新手引导、欢迎页、升级指引、教程工程下载和版本信息页 | [引导][onboard] · [帮助命令][help] |

新配置默认开启纯键盘作图，已有配置沿用设置中的开关。开启后选中节点按 `Ctrl+W` 顺向扩选，按 `Alt+Shift+Q` 关闭标签。按住 `Q` 打开饼盘，在中心松开后可继续按 `F` 居中、`Q` 选择准星处节点、`E` 接入或 `R` 摘除。命令面板可用 `Ctrl+K` 打开。[导航](builtin/objects/navigation.go) · [布局](builtin/objects/arrangements.go) · [批处理](builtin/objects/transformations.go) · [原版快捷键][keycommands]

原生入口见 [菜单与命令注册](builtin/presentation/menus.go)、[设置](internal/workbench/settings.go)、[菜单编辑器](internal/workbench/menu_editor.go)、[快捷键](internal/workbench/key_editor.go) 和 [窗口装配](cmd/project-graph/desktop.go)。

## 节点、内容与查找

原生版已注册文本、连接点、分组、笔迹、图片、SVG、媒体、网址、LaTeX、引用块和扩展实体，以及普通线、圆弧、样条、多目标无向边和同步关系。下表按选中对象后能完成的操作和可见效果列差异。[原版实体][entities] · [原版关系][edges] · [原生类型与能力](builtin/objects/types.go)

| 功能 | 进度 | 当前可用 | master 还有哪些操作 | 原版依据 |
|---|---|---|---|---|
| 文本输入 | 部分 | 画布原位编辑、中文输入、换行和提交键配置、Tab 拆分并继续编辑、自动或固定宽度、字号和边框 | 输入时自动补全、自动整理树和调整祖先分组，按粘贴长度决定宽度，空文本退格删除，按模板给新节点、分组和详情命名 | [输入逻辑][edit] · [输入设置][settings] |
| 文本批处理 | 部分 | 多节点合并、按分隔符拆分、详略交换、削头、剃尾、字体、字重、文本转分组 | 连续拆出字符时自动推开相邻单字节点、转引用块或按路径打开 | [文本工具][text] · [命令][textcmd] |
| 孪生节点 | 部分 | 可保存和绘制同步关系 | 从一个文本节点创建孪生节点，加入已有同步组，修改文字、颜色或详情时传播给同组成员，删除时维护成员关系 | [同步管理][twin] |
| 详情 | 部分 | 对象属性中编辑多行纯文本详情 | 画布详情按钮和悬浮预览，设置预览行数、字号和宽度，在详情窗口中编辑列表、链接、表格、代码块和数学公式 | [详情编辑][details] · [画布按钮][detailsbutton] |
| 搜索 | 部分 | 快速访问 `@` 定位节点、`#` 搜索标签 | 正则、区分大小写、限定选中对象或选区包围框，命中内容高亮及上一项、下一项跳转 | [查找][find] · [匹配范围][findengine] |
| 标签与大纲 | 部分 | 属性可写标签，可从搜索结果定位 | 把节点设为导航标签，浏览和拆分浮动标签按钮，缩小时突出标签，按图结构刷新大纲并跳转 | [标签面板][tag] · [大纲][outline] |
| 引用块 | 部分 | 支持 `#node=`、相对文件引用和打开目标工程 | 输入 `[[文件名]]` 查找或创建引用文件，选择源分组，生成和刷新内容缩略图，扫描哪些工程引用了当前文件或分组 | [文件扫描][refscan] · [缩略图][refpreview] · [反向引用][refs] |
| LaTeX | 部分 | 可编辑并保存公式源码 | 输入 `$…$` 时实时预览，结束编辑时转换完整公式，在专用窗口修改公式并在节点内排版显示 | [编辑][edit] · [公式窗口][latexedit] · [渲染][latex] |
| 网址 | 部分 | 可编辑地址、打开 HTTP 和 HTTPS 链接 | 分区显示标题和地址，分别处理悬浮、编辑与打开操作 | [网址绘制][url] · [双击行为][nodeedit] |
| 图片与 SVG | 部分 | 导入附件、绘制和等比例缩放 | 在图片、SVG 或引用块上用 Ctrl/⌘ 加滚轮缩放多选对象，修改 SVG 内部填充和描边，图片反色、交换红蓝通道、压缩、批量导出和设为背景 | [缩放][imgzoom] · [SVG][svg] · [图片命令][images] |
| 音视频 | 部分 | 打开原生媒体预览并播放、暂停 | 在画布节点内区分音视频、显示视频预览、播放进度以及加载、缺失和格式异常状态 | [媒体绘制][media] |
| 画笔 | 部分 | 自由绘制、笔迹命中、缩放和属性编辑 | 压感曲线，Shift 画直线，Ctrl/⌘ 加 Shift 限制为水平或竖直，点按上色和混色，Alt 加右拖调笔宽、画笔透明度快捷键 | [绘制][pen] · [笔宽][penctrl] |
| 颜色 | 部分 | 对象色板、颜色属性、批量着色、亮度和色相调整 | 渐变配色、颜色管理、画笔专用色板和背景图管理 | [颜色工具][color] · [背景管理][bg] |
| 逻辑节点 | 部分 | 如 `#ADD#` 可显示运算名和标记，快速访问 `=` 可计算表达式 | 从逻辑节点面板查看参数并创建节点，沿图关系执行计算、变量读写、字符串和节点操作，更新下游结果 | [逻辑节点面板][logic] · [执行引擎][compute] |

原生入口见 [文字输入](internal/workbench/stage.go)、[对象属性](builtin/objects/properties.go)、[快速访问](builtin/presentation/quick.go)、[引用与链接](builtin/presentation/content.go)、[节点绘制](builtin/presentation/draw.go)、[媒体](internal/workbench/media.go)、[画笔](builtin/objects/pen.go) 和 [逻辑节点显示名](builtin/presentation/logic.go)。

## 连线、分组与画布交互

| 功能 | 进度 | 当前可用 | master 还有哪些操作 | 原版依据 |
|---|---|---|---|---|
| 连线手势 | 部分 | 右键连接和切割，多源拖动、拖到空白创建，轨迹判断出入方向，手柄和 Ctrl / Ctrl+Shift 拖动改端点，起终点十字菜单 | 连线中插入连接点后立即以它为新起点继续连，切换为左键连接和切割，Ctrl 加滚轮旋转结构 | [连续连线][connect] · [形变][reshape] · [左键模式][mousemodes] |
| 批量改图 | 部分 | 全连接、横向和纵向串联、普通连线嫁接与摘除、视口选边、普通连线转圆弧、普通连线与无向边互转 | 多目标无向边的凸包、圆形绘制、逐端点定位和内外箭头 | [连接工具][connecttools] · [选边][selectedges] |
| 关系转换 | 部分 | 可选择创建类型和修改路由，拖动圆弧调偏移或标签 | 把现有普通线转换为圆弧或多目标无向边，再把无向边转回有向边 | [类型转换][convert] |
| 多目标无向边 | 部分 | 首个端点分别连向其他端点 | 拖动独立中心点、中心辐射、凸包与圆形显示，切换内向、外向、无箭头，重置各端在矩形上的相对位置 | [绘制][multi] · [中心点][movemulti] · [命令][mtucommands] |
| 分组层级 | 部分 | 分组、拆组、锁定、折叠、组内双击创建、整体拖动、缩小时显示大标题或隐藏内容 | Alt 移动选区到其他层级，分组转文本，祖先锁定约束，批量重命名，树转嵌套分组 | [跨层移动][order] · [进出分组][container] · [重命名][rename] · [树转分组][treesection] |
| 拖动对齐与避让 | 部分 | 网格吸附和六种边缘、中心对齐 | 按附近实体边缘或中心显示对齐参考线并吸附，内容变大时向上调整父框并递归推开同级分组 | [自动对齐][align] · [分组避让][collision] |
| 排布 | 部分 | 水平和垂直等距、紧排、统一文本宽度、方阵和递归紧排、从树根或选区向四个方向排列、翻转子树 | DAG 排布、树自动转为嵌套分组 | [排列][layout] · [树与 DAG][tree] |
| 纯键盘作图 | 部分 | 按方向选择、增选、单步移动和跳移，顺边和逆边扩选，准星单选或增选，Tab 创建子节点、反斜杠创建同级节点 | 按住方向键连续移动选区、创建分支时直接编辑连线、按住反引号并用 I/J/K/L 移动预览生成网状图 | [键盘引擎][keyboard] · [命令][keycommands] |
| 相机与画布提示 | 部分 | 按住平移或缩放、翻页、滚轮缩放动画、触控板手势、适应画布、还原视角、随机聚焦、切换背景网格 | 四向惯性移动、中心准星与树方向提示、按键与搜索反馈 | [相机][camera] · [视图命令][viewcmd] · [绘制层][render] |

原生入口见 [手势](internal/editor/gesture.go)、[定位端点](builtin/objects/anchors.go)、[改接与旋转](builtin/objects/reshape.go)、[关系绘制](internal/render/pipeline.go)、[分组](builtin/objects/section.go)、[命令与布局](builtin/objects/commands.go) 和 [样式与对齐](builtin/objects/styles.go)。

## 工程、导入导出与备份

| 功能 | 进度 | 当前可用 | master 还有哪些操作 | 原版依据 |
|---|---|---|---|---|
| 读取旧工程 | 缺少 | 原生 PRG v1、附件、未知字段往返 | 读取包含 MessagePack 的工程，升级早期 JSON 工程 | [文件结构][prg] · [旧 JSON 命令][upgrade] |
| 工程管理 | 部分 | 本地和远程分别打开、保存、另存与导出副本，最近文件和恢复草稿 | 在当前工程目录直接新建、打开所在目录、递归导入目录内的 PRG，在最近文件中查看与刷新缩略图 | [文件命令][filecmd] · [最近文件][recent] |
| 结构化导入 | 缺少 | 文字粘贴为单个节点，可通过预设创建对象 | 将缩进文本、Markdown 标题、网络描述和 Mermaid 解析为图，按文件夹结构生成节点或树 | [文本导入][import] · [目录导入][folder] |
| 图像与结构化导出 | 部分 | 导出 PRG 副本，复制树的缩进文本或 Markdown、选中节点的网络文本或 Mermaid | 全图或选区导出 SVG、PNG，Mermaid 的嵌套分组和详情选项 | [图像导出][graphics] · [文本导出][export] |
| 文件拖放与剪贴板 | 部分 | 跨工程复制对象、内部关系和附件，原位粘贴，粘贴纯文本 | 拖入多张图片、SVG、媒体和文本文件，复制或粘贴系统剪贴板位图，设置粘贴图像尺寸和压缩质量 | [文件拖放][drop] · [剪贴板][clip] · [原位粘贴][paste] |
| 附件管理 | 缺少 | 可在创建节点时选取并嵌入附件 | 集中列出、添加、导出、删除附件，清理未被任何实体引用的附件 | [附件窗口][assets] |
| 自动保存与备份 | 部分 | 按设置的间隔写恢复副本，关闭脏文档时可手动保存 | 定时原地保存、关闭时自动保存，手动或定时生成带时间戳的备份，设置两个备份路径、同目录或子目录策略、保留数量 | [备份服务][backup] · [备份选项][settings] |
| 分享与唤起 | 缺少 | 可在应用内跟随节点和文件引用 | 生成文件、当前视角、所选实体的 PRG 深链接，从外部应用唤起并定位 | [生成链接][share] · [处理链接][deeplink] |

原生入口见 [文件操作与恢复](internal/workbench/files.go)、[远程浏览器](internal/workbench/remote.go)、[附件](internal/workbench/assets.go)、[剪贴板格式](builtin/presentation/clipboard.go) 和 [图对象复制](builtin/objects/clipboard.go)。

## 扩展、自动化与服务

| 功能 | 进度 | 当前可用 | master 还有哪些操作 | 原版依据 |
|---|---|---|---|---|
| 扩展 | 部分 | 本地加载和停用 WASM 扩展，声明式原生面板、对象与命令，思维导图示例 | 原版扩展包安装、扩展市场入口、按扩展浏览主题和原版扩展实体点击回调。原生扩展接口按计划第 10 节独立定义 | [扩展设置][extensions] · [实体点击][extensionclick] |
| 命令行 | 缺少 | 主程序直接启动桌面编辑器，性能回归由独立工具运行 | 通过 `tool list`、`tool describe` 和 `tool invoke` 枚举、查看和调用工程工具 | [CLI][cli] |
| AI 与账户 | 缺少 | 本地编辑和用户配置的远程文件连接 | 登录与账户面板、AI 对话与工具窗口、根据所选文本生成树、网络或摘要。原版按服务配置启用相关入口 | [账户][account] · [AI 工具][ai] · [访问条件][flags] |
| 多人协作 | M10 | 同一进程的多个视图可共享一份文档 | 创建、加入和离开房间，其他成员的光标和聊天、远端修改同步与冲突处理。按计划在 M10 单独实施 | [协作窗口][room] · [协作服务][collab] |

原生入口见 [桌面启动](cmd/project-graph/main.go)、[扩展管理](internal/workbench/extensions.go) 和 [扩展 SDK](sdk/README.md)。多人协作的交付范围见 [开发顺序](PLAN.md#milestones)。

## 核对方式

原版链接固定到本次核对的提交。复核某项时，在原版的 [命令注册表][commands] 中查找启用条件和处理函数，再用相同选区、键鼠输入或文件在原生版操作。新增功能可在对应行更新剩余差异，行为齐全后移除该行。性能采样和硬件验证范围单独记录在 [M9 回归报告](benchmarks/M9.md)。

[prg]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/ProjectFile.ts
[bar]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/customization/global-menu.tsx#L56-L78
[popup]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/Settings.tsx#L554-L582
[defaults]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/Settings.tsx#L625-L925
[smart]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/Settings.tsx#L427-L483
[quick]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/customization/quick-settings.tsx
[toolbar]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/components/right-toolbar.tsx
[keyg]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/keybindsGlobal.tsx
[themes]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/themes/index.tsx
[settings]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/Settings.tsx
[locales]: https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src/locales
[sounds]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/customization/sounds.tsx
[effects]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/customization/effects.tsx
[tab]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/components/tab-context-menu.tsx
[modes]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/customization/window-open-modes.tsx
[windows]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L403-L451
[onboard]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/OnboardingWindow.tsx
[help]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L4020-L4287
[entities]: https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageObject/entity
[edges]: https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageObject/association
[edit]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/utilsControl.tsx
[text]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/textNodeSmartTools.tsx
[textcmd]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L3043-L3134
[twin]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/StageSyncAssociationManager.tsx
[details]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/NodeDetailsWindow.tsx
[detailsbutton]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/EntityDetailsButtonRenderer.tsx
[find]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/FindWindow.tsx
[findengine]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/contentSearchEngine/contentSearchEngine.tsx
[tag]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/TagWindow.tsx
[outline]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/OutlineWindow.tsx
[refscan]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataFileService/ReferenceFileScanner.tsx
[refpreview]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/ReferenceBlockRenderer.tsx
[refs]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/ReferencesWindow.tsx
[latexedit]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/LatexEditWindow.tsx
[latex]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/latexNode/LatexNodeRenderer.tsx
[url]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/urlNode/urlNodeRenderer.tsx
[nodeedit]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerNodeEdit.tsx
[imgzoom]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerImageScale.tsx
[svg]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageObject/entity/SvgNode.tsx
[images]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L2185-L2378
[media]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/mediaNode/MediaNodeRenderer.tsx
[pen]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerPenStrokeDrawing.tsx
[penctrl]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerPenStrokeControl.tsx
[color]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/colorSmartTools.tsx
[bg]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/BackgroundManagerWindow.tsx
[logic]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/AutoComputeWindow.tsx
[compute]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataGenerateService/autoComputeEngine/mainTick.tsx
[connect]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerNodeConnection.tsx#L105-L135
[reshape]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerAssociationReshape.tsx
[mousemodes]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1719-L1752
[connecttools]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/connectNodeSmartTools.tsx
[selectedges]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L2625-L2639
[convert]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L2722-L2750
[multi]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/entityRenderer/multiTargetUndirectedEdge/MultiTargetUndirectedEdgeRenderer.tsx
[movemulti]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/StageMultiTargetEdgeMove.tsx
[mtucommands]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L2872-L2954
[order]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerEntityLayerMoving.tsx
[container]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/StageSectionInOutManager.tsx
[rename]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerSectionEdit.tsx
[treesection]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L2058-L2081
[align]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/StageAutoAlignManager.tsx
[collision]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/SectionCollisionSolver.tsx
[layout]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/stageManager/concreteMethods/LayoutManager.tsx
[tree]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1957-L2100
[keyboard]: https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/keyboardOnlyEngine
[keycommands]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1754-L1931
[camera]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/stage/Camera.tsx
[viewcmd]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L513-L706
[render]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/render/canvas2d/renderer.tsx
[upgrade]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L3341-L3354
[filecmd]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1596-L1640
[recent]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/RecentFilesWindow.tsx
[import]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataGenerateService/stageImportEngine/stageImportEngine.tsx
[folder]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataGenerateService/generateFromFolderEngine/GenerateFromFolderEngine.tsx
[graphics]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L3484-L3532
[export]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataGenerateService/stageExportEngine/stageExportEngine.tsx
[drop]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/dragFileIntoStageEngine/dragFileIntoStageEngine.tsx
[clip]: https://github.com/graphif/project-graph/tree/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataManageService/copyEngine
[paste]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1683-L1709
[assets]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/AttachmentsWindow.tsx
[backup]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataFileService/AutoSaveBackupService.tsx
[share]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx#L1485-L1530
[deeplink]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/dataFileService/DeepLinkHandler.ts
[extensions]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/extensions.tsx
[extensionclick]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/controller/concrete/ControllerExtensionEntityClick.tsx
[cli]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/cli/ProjectGraphCli.ts
[account]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/SettingsWindow/account.tsx
[ai]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/AIToolsWindow.tsx
[flags]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/FeatureFlags.tsx
[room]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/sub/CollaborationWindow.tsx
[collab]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/collaboration/CollaborationService.tsx
[commands]: https://github.com/graphif/project-graph/blob/f42560719c192e3aad6a50033da7743826350e62/app/src/core/service/controlService/shortcutKeysEngine/shortcutKeysRegister.tsx
