import { Random } from "@/core/algorithm/random";
import { Project, service } from "@/core/Project";
import { SyncAssociationRenderer } from "@/core/render/canvas2d/utilsRenderer/SyncAssociationRenderer";
import { KeyBindsUI } from "@/core/service/controlService/shortcutKeysEngine/KeyBindsUI";
import {
  getLogicNodeRenderName,
  LogicNodeNameEnum,
  LogicNodeNameToRenderNameMap,
} from "@/core/service/dataGenerateService/autoComputeEngine/logicNodeNameEnum";
import { Settings } from "@/core/service/Settings";
import { TextNode } from "@/core/stage/stageObject/entity/TextNode";
import { getTextSize, resolveFontFamily } from "@/utils/font";
import { formatKeyBindSequenceToString } from "@/utils/keyDisplay";
import { hasLatexContent, renderLatexSvgImage, waitForLatex } from "@/utils/latexRendering";
import { Color, colorInvert, Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import i18next from "i18next";
import { toast } from "sonner";

type TextLatexRequest = {
  loading: boolean;
  exports: number;
  controller: AbortController;
  preamble: string;
  fontFamilySetting: string;
  fontSize: number;
  fontWeight: string;
  color: string;
  width?: number;
  pending: Promise<HTMLImageElement>;
};

@service("textNodeRenderer")
export class TextNodeRenderer {
  private readonly latexImages = new WeakMap<
    TextNode,
    { source: string; hasLatex: boolean; image?: HTMLImageElement; request?: TextLatexRequest; failed?: boolean }
  >();
  private readonly unwatchLatexSettings: (() => void)[];
  private readonly recent = new Map<TextNode, number>();
  private sweepTimer?: number;

  private release(node: TextNode) {
    const entry = this.latexImages.get(node);
    if (entry?.request?.exports) return;
    this.recent.delete(node);
    this.latexImages.delete(node);
    entry?.request?.controller.abort();
  }

  private scheduleSweep(delay = 180) {
    if (this.sweepTimer !== undefined) return;
    this.sweepTimer = window.setTimeout(() => {
      this.sweepTimer = undefined;
      const view = this.project.renderer.getCoverWorldRectangle();
      const now = performance.now();
      let bytes = 0;
      let pending = false;
      const hidden: TextNode[] = [];
      for (const [node, seen] of this.recent) {
        const entry = this.latexImages.get(node);
        if (!entry?.request || entry.failed) {
          this.recent.delete(node);
          continue;
        }
        const visible =
          this.project.canvas.element.isConnected &&
          view.isCollideWith(node.rectangle) &&
          node.getFontSize() * this.project.camera.currentScale > Settings.ignoreTextNodeTextRenderLessThanFontSize;
        if (!visible && now - seen >= 120 && !entry.request.exports && entry.request.loading) {
          this.release(node);
          continue;
        }
        if (entry.request.loading || entry.request.exports) pending = true;
        if (!visible && !entry.request.exports) {
          if (now - seen > 15000) {
            this.release(node);
            continue;
          }
          hidden.push(node);
        }
        if (entry.image) bytes += entry.image.width * entry.image.height * 4 + entry.image.src.length * 2;
      }
      for (const node of hidden) {
        if (bytes <= 24 * 1024 * 1024 && this.recent.size <= 128) break;
        const image = this.latexImages.get(node)?.image;
        if (image) bytes -= image.width * image.height * 4 + image.src.length * 2;
        this.release(node);
      }
      if (pending) this.scheduleSweep();
      else if (this.recent.size) this.scheduleSweep(2000);
    }, delay);
  }

  constructor(private readonly project: Project) {
    const wakeRenderer = () => {
      for (const node of this.recent.keys()) {
        const entry = this.latexImages.get(node);
        if (entry?.image && !Settings.latexMode) {
          if (node.sizeAdjust === "manual") node.forceAdjustHeightByText();
          else node.forceAdjustSizeByText();
        }
        this.release(node);
      }
      this.project.renderer.requestRedraw();
    };
    this.unwatchLatexSettings = [
      Settings.watch("latexMode", wakeRenderer),
      Settings.watch("latexPreamble", wakeRenderer),
    ];
  }

  dispose() {
    window.clearTimeout(this.sweepTimer);
    for (const node of this.recent.keys()) this.release(node);
    for (const unwatch of this.unwatchLatexSettings) unwatch();
  }

  renderTextNode(node: TextNode) {
    // 检查是否是逻辑节点
    const isLogicNode = this.project.autoComputeUtils.isNameIsLogicNode(node.text);
    const renderedFontSize = node.getFontSize() * this.project.camera.currentScale;
    const exportImages = this.project.renderer.latexForExport;
    const exported = exportImages?.get(node);
    const shouldRenderText = !!exported || renderedFontSize > Settings.ignoreTextNodeTextRenderLessThanFontSize;
    if (
      exportImages &&
      !exported &&
      shouldRenderText &&
      Settings.latexMode &&
      !Settings.protectingPrivacy &&
      !isLogicNode &&
      hasLatexContent(node.text || "")
    ) {
      throw new Error(i18next.t("latexEditor.exportChanged", { ns: "common" }));
    }
    const latex = exportImages ? exported : this.getLatexImage(node, isLogicNode, shouldRenderText);

    // 节点身体矩形
    let fillColor = node.color;
    if (renderedFontSize < Settings.ignoreTextNodeTextRenderLessThanFontSize && fillColor.a === 0) {
      const color = this.project.stageStyleManager.currentStyle.StageObjectBorder.clone();
      color.a = 0.2;
      fillColor = color;
    }

    // 强制隐藏开关优先级最高（true = 强制隐藏所有边框）；否则根据节点自身的 borderStyle 决定
    const effectiveBorderStyle = Settings.forceHideTextNodeBorder ? "none" : node.borderStyle;
    const viewBorderWidth = node.getBorderWidth() * this.project.camera.currentScale;

    const nodeViewRect = new Rectangle(
      this.project.renderer.transformWorld2View(node.rectangle.location),
      node.rectangle.size.multiply(this.project.camera.currentScale),
    );

    if (effectiveBorderStyle === "none") {
      // 无边框：只渲染背景填充，不绘制边框
      this.project.shapeRenderer.renderRect(nodeViewRect, fillColor, Color.Transparent, 0, node.getBorderRadius());
    } else if (effectiveBorderStyle === "dashed") {
      // 虚线边框：先渲染背景，再渲染虚线边框
      this.project.shapeRenderer.renderRect(nodeViewRect, fillColor, Color.Transparent, 0, node.getBorderRadius());
      this.project.shapeRenderer.renderDashedRect(
        nodeViewRect,
        Color.Transparent,
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
        viewBorderWidth,
        node.getBorderRadius(),
        12 * this.project.camera.currentScale,
      );
    } else {
      // 实线边框（默认）
      this.project.shapeRenderer.renderRect(
        nodeViewRect,
        fillColor,
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
        viewBorderWidth,
        node.getBorderRadius(),
      );
    }

    // 如果是逻辑节点，在内部边缘绘制标记
    if (isLogicNode) {
      this.renderLogicNodeWarningTrap(node);
    }

    // 视野缩放过小就不渲染内部文字
    if (shouldRenderText) {
      this.renderTextNodeTextLayer(node, latex);
    }

    if (node.isEditing) {
      this.project.shapeRenderer.renderRect(
        nodeViewRect,
        Color.Transparent,
        this.project.stageStyleManager.currentStyle.effects.successShadow.toNewAlpha(
          Settings.textNodeEditModeOutlineOpacity,
        ),
        1,
        node.getBorderRadius(),
      );
      // 在外面增加一个虚线框
      this.project.collisionBoxRenderer.render(
        node.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxSelected,
        true,
      );
    }

    if (node.isSelected && !node.isEditing) {
      // 在外面增加一个框
      this.project.collisionBoxRenderer.render(
        node.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxSelected,
      );
      // 改变大小的拖拽
      if (node.sizeAdjust === "manual") {
        const resizeHandleRect = node.getResizeHandleRect();
        const viewResizeHandleRect = this.project.renderer.transformWorld2View(resizeHandleRect);
        this.project.shapeRenderer.renderRect(
          viewResizeHandleRect,
          this.project.stageStyleManager.currentStyle.CollideBoxSelected,
          this.project.stageStyleManager.currentStyle.StageObjectBorder,
          2 * this.project.camera.currentScale,
          8 * this.project.camera.currentScale,
        );
        // 渲染箭头指示
        this.project.shapeRenderer.renderResizeArrow(
          viewResizeHandleRect,
          this.project.stageStyleManager.currentStyle.StageObjectBorder,
          2 * this.project.camera.currentScale,
        );
      }
      // 渲染键盘树形模式方向提示（仅在键盘操作模式下且非编辑状态时显示）
      if (
        this.project.keyboardOnlyEngine.isOpenning() &&
        !node.isEditing &&
        Settings.showTreeDirectionHint &&
        !this.project.stage.some((so) => so.isSelected && so !== node)
      ) {
        this.renderKeyboardTreeHint(node);
      }

      // 渲染孪生同步关系的星形虚线（以选中节点为中心，连向所有孪生兄弟的中心）
      SyncAssociationRenderer.renderSyncLines(this.project, node);
    }
    // 用户不建议放大标签，所以这里注释掉了，但又有用户觉得这个也挺好，所以加个设置项
    if (Settings.enableTagTextNodesBigDisplay) {
      // TODO：标签待做，这里先注释掉
      // if (this.project.stageManager.TagOptions.getTagUUIDs().includes(node.uuid)) {
      //   if (this.project.camera.currentScale < 0.25) {
      //     const scaleRate = 5;
      //     const rect = node.collisionBox.getRectangle();
      //     const rectBgc =
      //       node.color.a === 0 ? this.project.stageStyleManager.currentStyle.Background.clone() : node.color.clone();
      //     rectBgc.a = 0.5;
      //     this.project.shapeRenderer.renderRectFromCenter(
      //       this.project.renderer.transformWorld2View(rect.center),
      //       rect.width * scaleRate * this.project.camera.currentScale,
      //       rect.height * scaleRate * this.project.camera.currentScale,
      //       rectBgc,
      //       this.project.stageStyleManager.currentStyle.StageObjectBorder,
      //       2 * this.project.camera.currentScale,
      //       Renderer.NODE_ROUNDED_RADIUS * scaleRate * this.project.camera.currentScale,
      //     );
      //     this.project.textRenderer.renderTextFromCenter(
      //       node.text,
      //       this.project.renderer.transformWorld2View(rect.center),
      //       Renderer.FONT_SIZE * scaleRate * this.project.camera.currentScale,
      //       this.project.stageStyleManager.currentStyle.StageObjectBorder,
      //     );
      //   }
      // }
    }
  }

  public hasRenderedLatex(node: TextNode) {
    const entry = this.latexImages.get(node);
    return Settings.latexMode && entry?.source === node.text && !!entry.image;
  }

  public retryLatex(node: TextNode) {
    const entry = this.latexImages.get(node);
    if (entry?.failed) {
      entry.request = undefined;
      entry.failed = false;
      this.project.renderer.requestRedraw();
    }
  }

  public async prepareLatexImage(node: TextNode, signal: AbortSignal) {
    if (!Settings.latexMode || Settings.protectingPrivacy || !hasLatexContent(node.text || "")) return;
    signal.throwIfAborted();
    if (node.isEditing) throw new Error(i18next.t("latexEditor.finishEditing", { ns: "common" }));
    const isLogicNode = this.project.autoComputeUtils.isNameIsLogicNode(node.text);
    if (isLogicNode) return;
    this.retryLatex(node);
    this.getLatexImage(node, false, true, true);
    const entry = this.latexImages.get(node);
    const request = entry?.request;
    if (!entry || !request) return;
    request.exports++;
    let image: HTMLImageElement;
    try {
      image = await waitForLatex(request.pending, signal);
    } finally {
      request.exports--;
    }
    signal.throwIfAborted();
    if (entry.request !== request || entry.source !== node.text || request.controller.signal.aborted) {
      throw new Error(i18next.t("latexEditor.exportChanged", { ns: "common" }));
    }
    const scale = Math.min(1, (request.width ?? image.width) / image.width);
    node.setRenderedLatexSize(image.width * scale, image.height * scale);
    return { image, scale };
  }

  private getLatexImage(node: TextNode, isLogicNode: boolean, shouldRenderText: boolean, exporting = false) {
    let entry = this.latexImages.get(node);
    if (!Settings.latexMode || isLogicNode) {
      entry?.request?.controller.abort();
      if (entry?.image) {
        if (node.sizeAdjust === "manual") node.forceAdjustHeightByText();
        else node.forceAdjustSizeByText();
      }
      this.latexImages.delete(node);
      return;
    }
    if (!shouldRenderText || Settings.protectingPrivacy || node.isEditing) return;
    if (entry?.source !== node.text) {
      entry?.request?.controller.abort();
      entry = { source: node.text, hasLatex: hasLatexContent(node.text || "") };
      this.latexImages.set(node, entry);
    }
    if (!entry?.hasLatex) return;
    if (!entry.failed) {
      const now = performance.now();
      const last = this.recent.get(node);
      if (last === undefined || now - last >= 120) {
        this.recent.delete(node);
        this.recent.set(node, now);
        this.scheduleSweep();
      }
    }

    const fontSize = node.getFontSize();
    const fontFamilySetting = node.fontFamily || Settings.defaultFontFamily;
    const fontWeight = node.fontWeight;
    const color = (
      node.color.a === 1 ? colorInvert(node.color) : colorInvert(this.project.stageStyleManager.currentStyle.Background)
    ).toString();
    const width = node.sizeAdjust === "manual" ? Math.max(1, node.rectangle.width - node.getPadding() * 2) : undefined;
    const preamble = Settings.latexPreamble;
    const previous = entry.request;
    if (
      !previous ||
      previous.preamble !== preamble ||
      previous.fontFamilySetting !== fontFamilySetting ||
      previous.fontSize !== fontSize ||
      previous.fontWeight !== fontWeight ||
      previous.color !== color ||
      (previous.width !== width && (exporting || !this.project.controller.entityResize.isResizing(node)))
    ) {
      previous?.controller.abort();
      window.clearTimeout(this.sweepTimer);
      this.sweepTimer = undefined;
      this.scheduleSweep();
      const controller = new AbortController();
      const pending = renderLatexSvgImage(
        {
          source: node.text,
          kind: "text",
          preamble,
          fontFamily: resolveFontFamily(node.fontFamily, node.fontWeight),
          fontSize,
          fontWeight,
          color,
          width,
        },
        controller.signal,
      );
      const request = {
        loading: true,
        exports: 0,
        controller,
        pending,
        preamble,
        fontFamilySetting,
        fontSize,
        fontWeight,
        color,
        width,
      };
      entry.failed = false;
      entry.request = request;
      const requestedEntry = entry;
      void pending.then(
        (image) => {
          if (this.latexImages.get(node) !== requestedEntry || requestedEntry.request !== request) return;
          request.loading = false;
          requestedEntry.image = image;
          this.scheduleSweep();
          if (!this.project.renderer.isOverView(this.project.renderer.getCoverWorldRectangle(), node)) {
            this.project.renderer.requestRedraw();
          }
        },
        (error: unknown) => {
          if (this.latexImages.get(node) !== requestedEntry || requestedEntry.request !== request) return;
          if (controller.signal.aborted) return;
          requestedEntry.image = undefined;
          requestedEntry.failed = true;
          if (node.sizeAdjust === "manual") node.forceAdjustHeightByText();
          else node.forceAdjustSizeByText();
          this.project.renderer.requestRedraw();
          if (!exporting) {
            toast.error(i18next.t("latexEditor.renderFailed", { ns: "common" }), {
              description: error instanceof Error ? error.message : String(error),
              action: {
                label: i18next.t("latexEditor.retry", { ns: "common" }),
                onClick: () => this.retryLatex(node),
              },
            });
          }
        },
      );
    }
    if (entry.image) {
      const scale = Math.min(1, (width ?? entry.image.width) / entry.image.width);
      node.setRenderedLatexSize(entry.image.width * scale, entry.image.height * scale);
      return { image: entry.image, scale };
    }
  }

  /**
   * 渲染键盘树形模式下的方向提示：
   * - 当前预测生长方向：在生长位置渲染叉号（X），若该位置有可连接实体则高亮并渲染预览连线
   * - 其余三个方向：显示对应的方向切换快捷键，颜色较淡
   * - 广度生长：显示反斜杠快捷键
   * 布局要求：
   * - 顶部和底部提示：居中对齐，标题和快捷键分两行显示
   * - 左侧提示：文字右侧紧贴节点左侧，标题和快捷键分两行显示
   * - 右侧提示：文字左侧紧贴节点右侧，标题和快捷键分两行显示
   * - 标题字体很小，快捷键字体稍大
   */
  private renderKeyboardTreeHint(node: TextNode): void {
    const direction = this.project.keyboardOnlyTreeEngine.getNodePreDirection(node);
    const rect = node.collisionBox.getRectangle();
    const viewRect = this.project.renderer.transformWorld2View(rect);

    const tabColor = this.project.stageStyleManager.currentStyle.CollideBoxSelected.clone();
    tabColor.a = 0.8;
    const hintColor = this.project.stageStyleManager.currentStyle.StageObjectBorder.clone();
    hintColor.a = 0.45;

    // 从 KeyBindsUI 获取实际的快捷键
    const allUIKeyBinds = KeyBindsUI.getAllUIKeyBinds();
    const getKeyById = (id: string): string => {
      const keyBind = allUIKeyBinds.find((kb) => kb.id === id);
      return keyBind ? formatKeyBindSequenceToString(keyBind.key, "+", ",") : id;
    };

    // 获取快捷键标题
    const getKeyTitle = (id: string): string => {
      return i18next.t(`${id}.title`, { ns: "keyBinds", defaultValue: "" });
    };

    const tabKey = getKeyById("generateNodeTreeWithDeepMode");
    const backslashKey = getKeyById("generateNodeTreeWithBroadMode");

    const titleFontSize = 14;
    const keyFontSizeActive = 16;
    const keyFontSizeInactive = 15;
    const GAP = 28;

    const enableProbeConnect = Settings.enableTreeGenerateConnectByProbe;
    // 用生长探测线（线段相交）检测是否有可连接目标，比点命中范围更大
    const connectTarget = enableProbeConnect
      ? this.project.keyboardOnlyTreeEngine.findConnectTargetByGrowthLine(node, direction)
      : null;
    const hasConnectTarget = connectTarget !== null;

    if (enableProbeConnect) {
      // 渲染生长探测虚线：从当前节点边缘中点 → 探测线终点
      const growthLineStart = this.project.keyboardOnlyTreeEngine.getGrowthLineStart(node, direction);
      const growthLineEnd = this.project.keyboardOnlyTreeEngine.getGrowthLineEnd(node, direction);
      const probeLineColor = hasConnectTarget ? tabColor.clone() : hintColor.clone();
      probeLineColor.a = hasConnectTarget ? 0.8 : 0.4;
      this.project.curveRenderer.renderDashedLine(
        this.project.renderer.transformWorld2View(growthLineStart),
        this.project.renderer.transformWorld2View(growthLineEnd),
        probeLineColor,
        hasConnectTarget ? 2 : 1.5,
        8,
      );
    }

    // 有可连接目标时：渲染从当前节点边缘 → 目标节点对应边缘的预览连线
    if (enableProbeConnect && hasConnectTarget) {
      const targetRect = connectTarget.collisionBox.getRectangle();
      let previewLineStart: Vector = rect.rightCenter;
      let previewLineEnd: Vector = targetRect.leftCenter;
      switch (direction) {
        case "right":
          previewLineStart = rect.rightCenter;
          previewLineEnd = targetRect.leftCenter;
          break;
        case "left":
          previewLineStart = rect.leftCenter;
          previewLineEnd = targetRect.rightCenter;
          break;
        case "up":
          previewLineStart = rect.topCenter;
          previewLineEnd = targetRect.bottomCenter;
          break;
        case "down":
          previewLineStart = rect.bottomCenter;
          previewLineEnd = targetRect.topCenter;
          break;
      }
      const previewLineColor = tabColor.clone();
      previewLineColor.a = 0.6;
      this.project.curveRenderer.renderDashedLine(
        this.project.renderer.transformWorld2View(previewLineStart),
        this.project.renderer.transformWorld2View(previewLineEnd),
        previewLineColor,
        1.5,
        8,
      );
    }

    // 获取进入编辑模式的快捷键设置
    const startEditMode = Settings.textNodeStartEditMode;
    const startEditKeyMap: Record<string, string> = {
      enter: "Enter",
      ctrlEnter: "Ctrl + Enter",
      altEnter: "Alt + Enter",
      shiftEnter: "Shift + Enter",
      space: "Space",
    };
    const startEditKey = startEditKeyMap[startEditMode] || "Enter";
    const startEditTitle = i18next.t("editModeHint.startEditTitle", { ns: "common", defaultValue: "" });

    // 渲染进入编辑模式提示（在顶部更上方）
    // 编辑提示需要在向上提示的上方，间距 = 标题行 + 快捷键行 + 额外间隔，均随字体缩放
    const upBlockHeight = (titleFontSize + keyFontSizeInactive) * 1.5;
    const editModeGap = GAP + upBlockHeight;
    const editModeViewPos = viewRect.topCenter.add(new Vector(0, -editModeGap));
    const editModeColor = hintColor;

    // 渲染标题（第一行）
    if (startEditTitle) {
      const editModeTitlePos = editModeViewPos.subtract(new Vector(0, keyFontSizeInactive));
      this.project.textRenderer.renderTextFromCenter(startEditTitle, editModeTitlePos, titleFontSize, editModeColor);
    }
    // 渲染快捷键（第二行）
    const doubleClickText = i18next.t("editModeHint.doubleClick", { ns: "common", defaultValue: "双击" });
    const orText = i18next.t("editModeHint.or", { ns: "common", defaultValue: "或" });
    const editModeKeyText = `${doubleClickText} ${orText} ${startEditKey}`;
    this.project.textRenderer.renderTextFromCenter(
      editModeKeyText,
      editModeViewPos,
      keyFontSizeInactive,
      editModeColor,
    );

    // 顶部提示：居中对齐，分两行
    const upViewPos = viewRect.topCenter.add(new Vector(0, -GAP));
    if (direction === "up") {
      // 生长方向为上：根据是否有可连接实体决定显示内容
      if (hasConnectTarget) {
        // 有可连接实体：显示"Tab 连接节点"提示
        const connectTitle = i18next.t("connectExistingNode.title", { ns: "keyBinds", defaultValue: "连接节点" });
        const connectKey = tabKey;
        const connectTitlePos = upViewPos.subtract(new Vector(0, keyFontSizeActive));
        this.project.textRenderer.renderTextFromCenter(connectTitle, connectTitlePos, titleFontSize, tabColor);
        this.project.textRenderer.renderTextFromCenter(connectKey, upViewPos, keyFontSizeActive, tabColor);
      } else {
        // 无可连接实体：显示原有生长提示
        const upKey = `${tabKey}↑`;
        const upTitle = getKeyTitle("generateNodeTreeWithDeepMode");
        if (upTitle) {
          const upTitlePos = upViewPos.subtract(new Vector(0, keyFontSizeActive));
          this.project.textRenderer.renderTextFromCenter(upTitle, upTitlePos, titleFontSize, tabColor);
        }
        this.project.textRenderer.renderTextFromCenter(upKey, upViewPos, keyFontSizeActive, tabColor);
      }
    } else {
      // 非生长方向：显示方向切换快捷键
      const upKey = getKeyById("setNodeTreeDirectionUp");
      const upTitle = getKeyTitle("setNodeTreeDirectionUp");
      if (upTitle) {
        const upTitlePos = upViewPos.subtract(new Vector(0, keyFontSizeInactive));
        this.project.textRenderer.renderTextFromCenter(upTitle, upTitlePos, titleFontSize, hintColor);
      }
      this.project.textRenderer.renderTextFromCenter(upKey, upViewPos, keyFontSizeInactive, hintColor);
    }

    // 底部提示：居中对齐，分两行
    const downViewPos = viewRect.bottomCenter.add(new Vector(0, GAP));
    if (direction === "down") {
      // 生长方向为下：根据是否有可连接实体决定显示内容
      if (hasConnectTarget) {
        // 有可连接实体：显示"Tab 连接节点"提示
        const connectTitle = i18next.t("connectExistingNode.title", { ns: "keyBinds", defaultValue: "连接节点" });
        this.project.textRenderer.renderTextFromCenter(connectTitle, downViewPos, titleFontSize, tabColor);
        const connectKeyPos = downViewPos.add(new Vector(0, titleFontSize));
        this.project.textRenderer.renderTextFromCenter(tabKey, connectKeyPos, keyFontSizeActive, tabColor);
      } else {
        // 无可连接实体：显示原有生长提示
        const downKey = `${tabKey}↓`;
        const downTitle = getKeyTitle("generateNodeTreeWithDeepMode");
        if (downTitle) {
          this.project.textRenderer.renderTextFromCenter(downTitle, downViewPos, titleFontSize, tabColor);
        }
        const downKeyPos = downViewPos.add(new Vector(0, titleFontSize));
        this.project.textRenderer.renderTextFromCenter(downKey, downKeyPos, keyFontSizeActive, tabColor);
      }
    } else {
      // 非生长方向：显示方向切换快捷键
      const downKey = getKeyById("setNodeTreeDirectionDown");
      const downTitle = getKeyTitle("setNodeTreeDirectionDown");
      if (downTitle) {
        this.project.textRenderer.renderTextFromCenter(downTitle, downViewPos, titleFontSize, hintColor);
      }
      const downKeyPos = downViewPos.add(new Vector(0, titleFontSize));
      this.project.textRenderer.renderTextFromCenter(downKey, downKeyPos, keyFontSizeInactive, hintColor);
    }

    // 左侧提示：文字右侧紧贴节点左侧，分两行
    const leftViewPos = viewRect.leftCenter.add(new Vector(-GAP, 0));
    if (direction === "left") {
      // 生长方向为左：根据是否有可连接实体决定显示内容
      if (hasConnectTarget) {
        // 有可连接实体：显示"Tab 连接节点"提示
        const connectTitle = i18next.t("connectExistingNode.title", { ns: "keyBinds", defaultValue: "连接节点" });
        const connectTitleSize = getTextSize(connectTitle, titleFontSize);
        const connectKeySize = getTextSize(tabKey, keyFontSizeActive);
        const connectTitlePos = leftViewPos.subtract(
          new Vector(connectTitleSize.x, connectKeySize.y / 2 + connectTitleSize.y),
        );
        this.project.textRenderer.renderText(connectTitle, connectTitlePos, titleFontSize, tabColor);
        const connectKeyPos = leftViewPos.subtract(new Vector(connectKeySize.x, connectKeySize.y / 2));
        this.project.textRenderer.renderText(tabKey, connectKeyPos, keyFontSizeActive, tabColor);
      } else {
        // 无可连接实体：显示原有生长提示
        const leftKey = `${tabKey}←`;
        const leftTitle = getKeyTitle("generateNodeTreeWithDeepMode");
        const leftKeySize = getTextSize(leftKey, keyFontSizeActive);
        const leftTitleSize = leftTitle ? getTextSize(leftTitle, titleFontSize) : { x: 0, y: 0 };
        if (leftTitle) {
          const leftTitlePos = leftViewPos.subtract(new Vector(leftTitleSize.x, leftKeySize.y / 2 + leftTitleSize.y));
          this.project.textRenderer.renderText(leftTitle, leftTitlePos, titleFontSize, tabColor);
        }
        const leftKeyPos = leftViewPos.subtract(new Vector(leftKeySize.x, leftKeySize.y / 2));
        this.project.textRenderer.renderText(leftKey, leftKeyPos, keyFontSizeActive, tabColor);
      }
    } else {
      // 非生长方向：显示方向切换快捷键
      const leftKey = getKeyById("setNodeTreeDirectionLeft");
      const leftTitle = getKeyTitle("setNodeTreeDirectionLeft");
      const leftKeySize = getTextSize(leftKey, keyFontSizeInactive);
      const leftTitleSize = leftTitle ? getTextSize(leftTitle, titleFontSize) : { x: 0, y: 0 };
      if (leftTitle) {
        const leftTitlePos = leftViewPos.subtract(new Vector(leftTitleSize.x, leftKeySize.y / 2 + leftTitleSize.y));
        this.project.textRenderer.renderText(leftTitle, leftTitlePos, titleFontSize, hintColor);
      }
      const leftKeyPos = leftViewPos.subtract(new Vector(leftKeySize.x, leftKeySize.y / 2));
      this.project.textRenderer.renderText(leftKey, leftKeyPos, keyFontSizeInactive, hintColor);
    }

    // 右侧提示：文字左侧紧贴节点右侧，分两行
    const rightViewPos = viewRect.rightCenter.add(new Vector(GAP, 0));
    if (direction === "right") {
      // 生长方向为右：根据是否有可连接实体决定显示内容
      if (hasConnectTarget) {
        // 有可连接实体：显示"Tab 连接节点"提示
        const connectTitle = i18next.t("connectExistingNode.title", { ns: "keyBinds", defaultValue: "连接节点" });
        const connectTitleSize = getTextSize(connectTitle, titleFontSize);
        const connectKeySize = getTextSize(tabKey, keyFontSizeActive);
        const connectTitlePos = rightViewPos.subtract(new Vector(0, connectKeySize.y / 2 + connectTitleSize.y));
        this.project.textRenderer.renderText(connectTitle, connectTitlePos, titleFontSize, tabColor);
        const connectKeyPos = rightViewPos.subtract(new Vector(0, connectKeySize.y / 2));
        this.project.textRenderer.renderText(tabKey, connectKeyPos, keyFontSizeActive, tabColor);
      } else {
        // 无可连接实体：显示原有生长提示
        const rightKey = `${tabKey}→`;
        const rightTitle = getKeyTitle("generateNodeTreeWithDeepMode");
        const rightKeySize = getTextSize(rightKey, keyFontSizeActive);
        const rightTitleSize = rightTitle ? getTextSize(rightTitle, titleFontSize) : { x: 0, y: 0 };
        if (rightTitle) {
          const rightTitlePos = rightViewPos.subtract(new Vector(0, rightKeySize.y / 2 + rightTitleSize.y));
          this.project.textRenderer.renderText(rightTitle, rightTitlePos, titleFontSize, tabColor);
        }
        const rightKeyPos = rightViewPos.subtract(new Vector(0, rightKeySize.y / 2));
        this.project.textRenderer.renderText(rightKey, rightKeyPos, keyFontSizeActive, tabColor);
      }
    } else {
      // 非生长方向：显示方向切换快捷键
      const rightKey = getKeyById("setNodeTreeDirectionRight");
      const rightTitle = getKeyTitle("setNodeTreeDirectionRight");
      const rightKeySize = getTextSize(rightKey, keyFontSizeInactive);
      const rightTitleSize = rightTitle ? getTextSize(rightTitle, titleFontSize) : { x: 0, y: 0 };
      if (rightTitle) {
        const rightTitlePos = rightViewPos.subtract(new Vector(0, rightKeySize.y / 2 + rightTitleSize.y));
        this.project.textRenderer.renderText(rightTitle, rightTitlePos, titleFontSize, hintColor);
      }
      const rightKeyPos = rightViewPos.subtract(new Vector(0, rightKeySize.y / 2));
      this.project.textRenderer.renderText(rightKey, rightKeyPos, keyFontSizeInactive, hintColor);
    }

    // 反斜杠（\）广度生长：渲染在节点的左下角，远离四个方向提示
    const parents = this.project.graphMethods.nodeParentArray(node);
    if (parents.length === 1) {
      // 将提示渲染在节点左下角，间距较小以贴近节点
      const CORNER_GAP_X = 28;
      const CORNER_GAP_Y = 28;
      // 渲染在节点左下角
      const previewViewPos = viewRect.leftBottom.add(new Vector(-CORNER_GAP_X, CORNER_GAP_Y));

      // 获取反斜杠快捷键的标题
      const backslashTitle = getKeyTitle("generateNodeTreeWithBroadMode");
      const backslashKeySize = getTextSize(backslashKey, keyFontSizeInactive);
      const backslashTitleSize = backslashTitle ? getTextSize(backslashTitle, titleFontSize) : { x: 0, y: 0 };

      // 渲染标题（第一行）
      if (backslashTitle) {
        const backslashTitlePos = previewViewPos.subtract(
          new Vector(backslashTitleSize.x, backslashKeySize.y / 2 + backslashTitleSize.y),
        );
        this.project.textRenderer.renderText(backslashTitle, backslashTitlePos, titleFontSize, hintColor);
      }
      // 渲染快捷键（第二行）
      const backslashKeyPos = previewViewPos.subtract(new Vector(backslashKeySize.x, backslashKeySize.y / 2));
      this.project.textRenderer.renderText(backslashKey, backslashKeyPos, keyFontSizeInactive, hintColor);
    }
  }

  /**
   * 为逻辑节点在内部边缘绘制「」标记
   */
  private renderLogicNodeWarningTrap(node: TextNode) {
    const scale = this.project.camera.currentScale;
    const nodeViewRect = new Rectangle(
      this.project.renderer.transformWorld2View(node.rectangle.location),
      node.rectangle.size.multiply(scale),
    );

    // 使用样式管理器中的边框颜色
    const markerColor = this.project.stageStyleManager.currentStyle.effects.successShadow.toNewAlpha(0.5);
    const lineWidth = 6 * scale;

    // 计算内边缘的位置（距离边界有一定间距）
    const padding = 10 * scale;
    const innerLeft = nodeViewRect.left + padding;
    const innerRight = nodeViewRect.right - padding;
    const innerTop = nodeViewRect.top + padding;
    const innerBottom = nodeViewRect.bottom - padding;
    const middleX = (innerLeft + innerRight) / 2;

    // 左侧标记「
    // |
    this.project.curveRenderer.renderSolidLine(
      new Vector(innerLeft, innerTop),
      new Vector(innerLeft, innerBottom),
      markerColor,
      lineWidth,
    );
    // 绘制左侧横线
    this.project.curveRenderer.renderSolidLine(
      new Vector(innerLeft, innerTop),
      new Vector(middleX, innerTop),
      markerColor,
      lineWidth,
    );

    // 右侧标记」
    // |
    this.project.curveRenderer.renderSolidLine(
      new Vector(innerRight, innerTop),
      new Vector(innerRight, innerBottom),
      markerColor,
      lineWidth,
    );
    // 绘制右侧横线
    this.project.curveRenderer.renderSolidLine(
      new Vector(innerRight, innerBottom),
      new Vector(middleX, innerBottom),
      markerColor,
      lineWidth,
    );
  }

  /**
   * 画节点文字层信息
   * @param node
   */
  private renderTextNodeTextLayer(node: TextNode, latex?: { image: HTMLImageElement; scale: number }) {
    // 编辑状态
    if (node.isEditing) {
      // 编辑状态下，在节点顶部显示"正在编辑模式"，底部显示换行和退出提示
      if (Settings.showEditModeHint) {
        const hintColor = this.project.stageStyleManager.currentStyle.StageObjectBorder.clone();
        hintColor.a = 0.5;
        const titleColor = this.project.stageStyleManager.currentStyle.CollideBoxSelected.clone();
        titleColor.a = 0.8;

        // 快捷键映射
        const keyMap: Record<string, string> = {
          enter: "Enter",
          ctrlEnter: "Ctrl + Enter",
          altEnter: "Alt + Enter",
          shiftEnter: "Shift + Enter",
        };

        // 读取设置
        const lineBreakKey = keyMap[Settings.textNodeContentLineBreak] || "Shift + Enter";
        const exitEditKey = keyMap[Settings.textNodeExitEditMode] || "Enter";

        // 获取翻译
        const editingModeTitle = i18next.t("editModeHint.editingMode", { ns: "common", defaultValue: "正在编辑模式" });
        const lineBreakTitle = i18next.t("editModeHint.lineBreak", { ns: "common", defaultValue: "换行" });
        const exitEditTitle = i18next.t("editModeHint.exitEdit", { ns: "common", defaultValue: "退出编辑模式" });
        const orText = i18next.t("editModeHint.or", { ns: "common", defaultValue: "或" });

        const titleFontSize = 14;
        const keyFontSize = 16;
        const topCenterView = this.project.renderer.transformWorld2View(node.rectangle.topCenter);
        const bottomCenterView = this.project.renderer.transformWorld2View(node.rectangle.bottomCenter);

        // 顶部显示"正在编辑模式"
        this.project.textRenderer.renderTextFromCenter(
          editingModeTitle,
          topCenterView.add(new Vector(0, -(keyFontSize + 20))),
          titleFontSize,
          titleColor,
        );

        // 底部第一行：换行提示
        const lineBreakText = `${lineBreakKey} ${lineBreakTitle}`;
        this.project.textRenderer.renderTextFromCenter(
          lineBreakText,
          bottomCenterView.add(new Vector(0, keyFontSize + 20)),
          keyFontSize,
          hintColor,
        );

        // 底部第二行：退出编辑模式提示
        const exitEditText = `Esc ${orText} ${exitEditKey} ${exitEditTitle}`;
        this.project.textRenderer.renderTextFromCenter(
          exitEditText,
          bottomCenterView.add(new Vector(0, keyFontSize * 2 + 30)),
          keyFontSize,
          hintColor,
        );
      }
      return;
    }

    if (latex) {
      this.project.imageRenderer.renderImageElement(
        latex.image,
        this.project.renderer.transformWorld2View(node.rectangle.location.add(Vector.same(node.getPadding()))),
        latex.scale,
      );
      return;
    }

    const fontSize = node.getFontSize() * this.project.camera.currentScale;

    if (node.text === undefined) {
      this.project.textRenderer.renderTextFromCenter(
        "undefined",
        this.project.renderer.transformWorld2View(node.rectangle.center),
        fontSize,
        node.color.a === 1
          ? colorInvert(node.color)
          : colorInvert(this.project.stageStyleManager.currentStyle.Background),
      );
    } else if (this.project.autoComputeUtils.isNameIsLogicNode(node.text)) {
      // 检查下是不是逻辑节点
      let isFindLogicName = false;
      for (const key of Object.keys(LogicNodeNameToRenderNameMap)) {
        if (node.text === key) {
          isFindLogicName = true;
          const logicNodeName = key as LogicNodeNameEnum;
          this.project.textRenderer.renderTextFromCenter(
            getLogicNodeRenderName(logicNodeName),
            this.project.renderer.transformWorld2View(node.rectangle.center),
            fontSize,
            node.color.a === 1
              ? colorInvert(node.color)
              : colorInvert(this.project.stageStyleManager.currentStyle.Background),
          );
        }
      }
      if (!isFindLogicName) {
        // 未知的逻辑节点，可能是版本过低
        this.project.textRenderer.renderTextFromCenter(
          node.text,
          this.project.renderer.transformWorld2View(node.rectangle.center),
          fontSize,
          node.color.a === 1
            ? colorInvert(node.color)
            : colorInvert(this.project.stageStyleManager.currentStyle.Background),
        );
        this.project.shapeRenderer.renderRect(
          new Rectangle(
            this.project.renderer.transformWorld2View(
              node.rectangle.location.add(new Vector(Random.randomInt(-5, 5), Random.randomInt(-5, 5))),
            ),
            node.rectangle.size.multiply(this.project.camera.currentScale),
          ),
          node.color,
          new Color(255, 0, 0, 0.5),
          Random.randomFloat(1, 10) * this.project.camera.currentScale,
          node.getBorderRadius(),
        );
      }
    } else {
      this.project.textRenderer.renderMultiLineText(
        node.text,
        this.project.renderer.transformWorld2View(
          node.rectangle.location.add(Vector.same(node.getPadding())).add(new Vector(0, node.getFontSize() / 4)),
        ),
        fontSize,
        // Infinity,
        node.sizeAdjust === "manual"
          ? (node.rectangle.size.x - node.getPadding() * 2) * this.project.camera.currentScale
          : Infinity,
        node.color.a === 1
          ? colorInvert(node.color)
          : colorInvert(this.project.stageStyleManager.currentStyle.Background),
        1.5,
        undefined,
        node.fontFamily || undefined,
        node.fontWeight || undefined,
      );
    }
  }
}
