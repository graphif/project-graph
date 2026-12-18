import { Project, service } from "@/core/Project";
import { Settings } from "@/core/service/Settings";
import { MouseLocation } from "@/core/service/controlService/MouseLocation";
import { KeyBindsUI } from "@/core/service/controlService/shortcutKeysEngine/KeyBindsUI";
import { MediaPlaybackManager } from "@/core/service/mediaPlaybackService/MediaPlaybackManager";
import type { PreparedLatex } from "@/core/service/dataGenerateService/stageExportEngine/prepareLatexExport";
import { StageObject } from "@/core/stage/stageObject/abstract/StageObject";
import { ArcEdge } from "@/core/stage/stageObject/association/ArcEdge";
import { CubicCatmullRomSplineEdge } from "@/core/stage/stageObject/association/CubicCatmullRomSplineEdge";
import { LineEdge } from "@/core/stage/stageObject/association/LineEdge";
import { MultiTargetUndirectedEdge } from "@/core/stage/stageObject/association/MutiTargetUndirectedEdge";
import { getTextSize } from "@/utils/font";
import { isFrame, isMac } from "@/utils/platform";
import { Color, mixColors, Vector } from "@graphif/data-structures";
import { CubicBezierCurve, Rectangle } from "@graphif/shapes";
import i18next from "i18next";
import { GlobalMaskRenderer } from "./utilsRenderer/globalMaskRenderer";

const INPUT_REDRAW_MS = 120;
// Some extensions and asynchronously loaded assets still write directly to the stage.
const IDLE_REDRAW_MS = 500;
const CAMERA_REDRAW_THRESHOLD = 0.1; // CSS pixels

/**
 * 渲染器
 */
@service("renderer")
export class Renderer {
  /**
   * 节点上的文字大小
   */
  static FONT_SIZE = 32;
  static NODE_PADDING = 14;
  /// 节点的圆角半径
  static NODE_ROUNDED_RADIUS = 16;

  w = 0;
  h = 0;
  private pixelRatio = 0;
  // let canvasRect: Rectangle;
  renderedEdges: number = 0;

  /**
   * 记录每一项渲染的耗时
   * {
   *   [渲染项的名字]: ?ms
   * }
   */
  private readonly timings: { [key: string]: number } = {};

  deltaTime = 0;

  // 上一次记录fps的时间
  private fpsSampleStart = performance.now();
  // 自上一次记录fps以来的帧数是几
  frameCount = 0;
  frameIndex = 0; // 无穷累加
  // 上一次记录的fps数值
  fps = 0;
  private redrawRequested = true;
  private lastPaintTime = -Infinity;
  private paintedCameraX = 0;
  private paintedCameraY = 0;
  private paintedScale = 1;
  private paintedShakeX = 0;
  private paintedShakeY = 0;
  private paintedAnimation = false;
  latexForExport?: PreparedLatex;

  /**
   * 解决Canvas模糊问题
   * 它能让画布的大小和屏幕的大小保持一致
   */
  resizeWindow(newW: number, newH: number) {
    const scale = window.devicePixelRatio || 1;
    const { element, ctx } = this.project.canvas;
    const width = Math.round(newW * scale);
    const height = Math.round(newH * scale);
    if (
      this.w === newW &&
      this.h === newH &&
      this.pixelRatio === scale &&
      element.width === width &&
      element.height === height
    )
      return;
    this.w = newW;
    this.h = newH;
    this.pixelRatio = scale;
    if (element.width !== width) element.width = width;
    if (element.height !== height) element.height = height;
    element.style.width = `${newW}px`;
    element.style.height = `${newH}px`;
    ctx.imageSmoothingEnabled = Settings.antialiasing !== "disabled";
    if (Settings.antialiasing !== "disabled") ctx.imageSmoothingQuality = Settings.antialiasing;
    this.requestRedraw();
  }

  constructor(private readonly project: Project) {
    project.on("stage-commit", this.requestRedraw);
  }

  requestRedraw = () => {
    this.redrawRequested = true;
  };

  renderExportFrame(latex: PreparedLatex) {
    this.latexForExport = latex;
    try {
      this.requestRedraw();
      this.tick();
    } finally {
      this.latexForExport = undefined;
      this.requestRedraw();
    }
  }

  captureCanvas(width: number, height: number, center: Vector, scale: number, latex?: PreparedLatex) {
    const canvas = this.project.canvas;
    const camera = this.project.camera;
    const original = {
      element: canvas.element,
      ctx: canvas.ctx,
      width: this.w,
      height: this.h,
      pixelRatio: this.pixelRatio,
      location: camera.location,
      currentScale: camera.currentScale,
      targetScale: camera.targetScale,
      latex: this.latexForExport,
    };
    const target = document.createElement("canvas");
    const ctx = target.getContext("2d");
    if (!ctx) throw new Error("Canvas 2D context unavailable");
    try {
      canvas.element = target;
      canvas.ctx = ctx;
      this.resizeWindow(width, height);
      camera.location = center;
      camera.currentScale = scale;
      camera.targetScale = scale;
      this.latexForExport = latex;
      this.paintViewport();
      return target;
    } finally {
      canvas.element = original.element;
      canvas.ctx = original.ctx;
      this.w = original.width;
      this.h = original.height;
      this.pixelRatio = original.pixelRatio;
      camera.location = original.location;
      camera.currentScale = original.currentScale;
      camera.targetScale = original.targetScale;
      this.latexForExport = original.latex;
      this.requestRedraw();
    }
  }

  dispose() {
    this.project.off("stage-commit", this.requestRedraw);
  }

  /**
   * 渲染总入口
   * 建议此函数内部的调用就像一个清单一样，全是函数（这些函数都不是export的）。
   */
  tick() {
    if (this.project.canvas.ctx.isContextLost?.()) {
      this.requestRedraw();
      return;
    }
    this.resizeWindow(this.w, this.h);
    if (this.w <= 0 || this.h <= 0) return;
    const now = performance.now();
    const { location, currentScale, shakeLocation } = this.project.camera;
    const cameraMoved =
      Math.abs(location.x - this.paintedCameraX) * currentScale >= CAMERA_REDRAW_THRESHOLD ||
      Math.abs(location.y - this.paintedCameraY) * currentScale >= CAMERA_REDRAW_THRESHOLD ||
      (Math.abs(currentScale / this.paintedScale - 1) * Math.max(this.w, this.h)) / 2 >= CAMERA_REDRAW_THRESHOLD ||
      Math.abs(shakeLocation.x - this.paintedShakeX) >= CAMERA_REDRAW_THRESHOLD ||
      Math.abs(shakeLocation.y - this.paintedShakeY) >= CAMERA_REDRAW_THRESHOLD;
    const animating =
      this.project.effects.effectsCount > 0 ||
      this.project.contentSearch.searchResultNodes.length > 0 ||
      MediaPlaybackManager.isPlayingIn(this.project);
    if (!this.redrawRequested && !cameraMoved) {
      if (Settings.isPauseRenderWhenManipulateOvertime && this.project.controller.isManipulateOverTime(now)) return;
      if (
        !animating &&
        !this.paintedAnimation &&
        now - this.project.controller.lastManipulateTime >= INPUT_REDRAW_MS &&
        now - this.lastPaintTime < IDLE_REDRAW_MS
      ) {
        return;
      }
    }

    this.redrawRequested = false;
    this.paintedCameraX = location.x;
    this.paintedCameraY = location.y;
    this.paintedScale = currentScale;
    this.paintedShakeX = shakeLocation.x;
    this.paintedShakeY = shakeLocation.y;
    this.paintedAnimation = animating;
    this.updateFPS(now);
    this.paintViewport();
  }

  private paintViewport() {
    const { element, ctx } = this.project.canvas;
    // Resizing a backing store or restoring a lost context resets the drawing transform.
    ctx.setTransform(element.width / this.w, 0, 0, element.height / this.h, 0, 0);
    const viewRectangle = this.getCoverWorldRectangle();
    this.renderBackground(viewRectangle);
    this.renderMainStageElements(viewRectangle);

    GlobalMaskRenderer.renderMask(this.project, MouseLocation.vector(), Settings.stealthModeReverseMask);

    this.renderViewElements(viewRectangle);
  }

  // eslint-disable-next-line @typescript-eslint/no-unused-vars
  private renderViewElements(_viewRectangle: Rectangle) {
    this.renderRemoteCursors();
    this.project.keyBindHintEngine.update();
    this.project.keyBindHintEngine.render();
    this.renderSpecialKeys();
    this.renderCenterPointer();
    this.renderDebugDetails();
  }

  private renderRemoteCursors() {
    const presences = new Map(
      this.project.collaboration.currentPresences.map((presence) => [presence.sessionId, presence]),
    );
    const ctx = this.project.canvas.ctx;
    for (const cursor of this.project.collaboration.getRemoteCursors()) {
      const presence = presences.get(cursor.sessionId);
      if (!presence) continue;
      const location = this.transformWorld2View(new Vector(cursor.x, cursor.y));
      const label = presence.name || presence.email;
      ctx.save();
      ctx.translate(location.x, location.y);
      ctx.fillStyle = presence.color;
      ctx.strokeStyle = "#ffffff";
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.moveTo(0, 0);
      ctx.lineTo(0, 17);
      ctx.lineTo(4.5, 12.5);
      ctx.lineTo(8, 20);
      ctx.lineTo(11.5, 18.5);
      ctx.lineTo(8, 11.5);
      ctx.lineTo(14, 11.5);
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
      ctx.font = "12px sans-serif";
      ctx.textBaseline = "middle";
      const width = ctx.measureText(label).width + 12;
      ctx.fillRect(13, 18, width, 20);
      ctx.fillStyle = "#ffffff";
      ctx.fillText(label, 19, 28);
      ctx.restore();
    }
    for (const chat of this.project.collaboration.getRemoteCursorChats()) {
      const presence = presences.get(chat.sessionId);
      if (!presence) continue;
      const location = this.transformWorld2View(new Vector(chat.x, chat.y));
      ctx.save();
      ctx.font = "12px sans-serif";
      ctx.textBaseline = "middle";
      const width = Math.min(ctx.measureText(chat.text).width + 16, 240);
      ctx.fillStyle = presence.color;
      ctx.fillRect(location.x + 13, location.y + 18, width, 22);
      ctx.fillStyle = "#ffffff";
      ctx.fillText(chat.text, location.x + 21, location.y + 29);
      ctx.restore();
    }
  }

  private renderMainStageElements(viewRectangle: Rectangle) {
    // 先渲染主场景
    this.renderStageElementsWithoutReactions(viewRectangle);
    // 交互相关的
    this.project.drawingControllerRenderer.renderTempDrawing();
    this.renderWarningStageObjects();
    this.renderHoverCollisionBox();
    this.renderSelectingRectangle();
    this.renderCuttingLine();
    this.renderConnectingLine();
    this.renderKeyboardOnly();
    this.rendererLayerMovingLine();
    this.project.searchContentHighlightRenderer.render(this.frameIndex, viewRectangle);
    // renderViewRectangle(viewRectangle);
  }

  // 渲染一切实体相关的要素
  private renderStageElementsWithoutReactions(viewRectangle: Rectangle) {
    this.project.entityRenderer.renderAllSectionsBackground(viewRectangle);
    this.renderEntities(viewRectangle);
    this.renderEdges(viewRectangle); // 先渲染实体再渲染连线，因为连线要在图片上面
    this.project.entityRenderer.renderAllSectionsBigTitle(viewRectangle);
    this.renderTags(viewRectangle);
    // debug

    // debugRender();
  }

  // 是否超出了视野之外
  isOverView(viewRectangle: Rectangle, entity: StageObject): boolean {
    return !viewRectangle.isCollideWith(entity.collisionBox.getRectangle());
  }

  // 渲染中心准星
  private renderCenterPointer() {
    if (!Settings.isRenderCenterPointer) {
      return;
    }
    const [r, g, b] = Settings.centerCrosshairColor;
    const color = new Color(r, g, b, Settings.centerCrosshairAlpha);
    const viewCenterLocation = this.transformWorld2View(this.project.camera.location);
    const shape = Settings.centerCrosshairShape;

    this.project.shapeRenderer.renderCircle(viewCenterLocation, 1, color, Color.Transparent, 0);

    if (shape === "crossDot") {
      for (let i = 0; i < 4; i++) {
        const degrees = i * 90;
        const shortLineStart = viewCenterLocation.add(new Vector(10, 0).rotateDegrees(degrees));
        const shortLineEnd = viewCenterLocation.add(new Vector(20, 0).rotateDegrees(degrees));
        this.project.curveRenderer.renderSolidLine(shortLineStart, shortLineEnd, color, 1);
      }
    } else if (shape === "tightCross") {
      for (let i = 0; i < 4; i++) {
        const degrees = i * 90;
        const lineEnd = viewCenterLocation.add(new Vector(20, 0).rotateDegrees(degrees));
        this.project.curveRenderer.renderSolidLine(viewCenterLocation, lineEnd, color, 1);
      }
    } else if (shape === "xShape") {
      for (let i = 0; i < 4; i++) {
        const degrees = i * 90 + 45;
        const shortLineStart = viewCenterLocation.add(new Vector(10, 0).rotateDegrees(degrees));
        const shortLineEnd = viewCenterLocation.add(new Vector(20, 0).rotateDegrees(degrees));
        this.project.curveRenderer.renderSolidLine(shortLineStart, shortLineEnd, color, 1);
      }
    } else if (shape === "circleDot") {
      this.project.shapeRenderer.renderCircle(viewCenterLocation, 15, Color.Transparent, color, 1);
    } else if (shape === "iBeam") {
      const cameraScale = this.project.camera.currentScale;
      let autoLevel = 0;
      if (Settings.newNodeScaleByCamera) {
        autoLevel = Math.round(-2 * Math.log2(cameraScale)) + Settings.newNodeScaleByCameraOffset;
      }
      const fontSize = Renderer.FONT_SIZE * 2 ** (autoLevel / 2);
      const padding = (fontSize / Renderer.FONT_SIZE) * Renderer.NODE_PADDING;
      const textNodeHeight = fontSize * 1.5 + padding * 2;
      const viewHalfHeight = (textNodeHeight * cameraScale) / 2;

      const top = viewCenterLocation.add(new Vector(0, -viewHalfHeight));
      const bottom = viewCenterLocation.add(new Vector(0, viewHalfHeight));
      this.project.curveRenderer.renderSolidLine(top, bottom, color, 1);

      const topLeft = top.add(new Vector(-8, 0));
      const topRight = top.add(new Vector(8, 0));
      this.project.curveRenderer.renderSolidLine(topLeft, topRight, color, 1);

      const bottomLeft = bottom.add(new Vector(-8, 0));
      const bottomRight = bottom.add(new Vector(8, 0));
      this.project.curveRenderer.renderSolidLine(bottomLeft, bottomRight, color, 1);
    }
  }

  /** 鼠标hover的边 */
  private renderHoverCollisionBox() {
    for (const edge of this.project.mouseInteraction.hoverEdges) {
      if (this.project.sectionMethods.isAssociationCoveredByBigTitleSection(edge)) {
        continue;
      }
      if (edge instanceof LineEdge && Settings.lineStyle === "straight") continue;
      if (edge instanceof LineEdge && Settings.lineStyle === "bezier") {
        const view = this.project.edgeRenderer.getEdgeView(edge);
        if (view.source.uuid !== view.target.uuid) continue;
      }
      this.project.collisionBoxRenderer.render(
        edge.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxPreSelected,
      );
    }
    for (const section of this.project.mouseInteraction.hoverSections) {
      if (this.project.sectionMethods.isEntityCoveredByBigTitleSection(section)) {
        continue;
      }
      this.project.collisionBoxRenderer.render(
        section.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxPreSelected,
      );
    }
    for (const multiTargetUndirectedEdge of this.project.mouseInteraction.hoverMultiTargetEdges) {
      if (this.project.sectionMethods.isAssociationCoveredByBigTitleSection(multiTargetUndirectedEdge)) {
        continue;
      }
      this.project.collisionBoxRenderer.render(
        multiTargetUndirectedEdge.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxPreSelected,
      );
    }
    for (const connectPoint of this.project.mouseInteraction.hoverConnectPoints) {
      if (this.project.sectionMethods.isEntityCoveredByBigTitleSection(connectPoint)) {
        continue;
      }
      this.project.collisionBoxRenderer.render(
        connectPoint.collisionBox,
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
      );
    }
  }

  /** 框选框 */
  private renderSelectingRectangle() {
    const rectangle = this.project.rectangleSelect.getRectangle();
    if (rectangle) {
      if (
        isMac
          ? this.project.controller.pressingKeySet.has("meta")
          : this.project.controller.pressingKeySet.has("control")
      ) {
        this.project.textRenderer.renderTextInRectangle(
          "!",
          this.transformWorld2View(rectangle),
          this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
        );
      }
      if (this.project.controller.pressingKeySet.has("shift")) {
        this.project.textRenderer.renderTextInRectangle(
          "+",
          this.transformWorld2View(rectangle),
          this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
        );
      }

      // 只有当移动距离超过阈值时才显示文字提示
      const moveDistance = this.project.rectangleSelect.getSelectMoveDistance();
      const minMoveDistance = 10; // 最小移动距离阈值
      const shouldShowText = moveDistance > minMoveDistance;

      const selectMode = this.project.rectangleSelect.getSelectMode();
      if (selectMode === "intersect") {
        this.project.shapeRenderer.renderRect(
          this.transformWorld2View(rectangle),
          this.project.stageStyleManager.currentStyle.SelectRectangleFill,
          this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
          1,
          Renderer.NODE_ROUNDED_RADIUS,
        );
        // 碰撞框选的提示
        if (shouldShowText) {
          const text = i18next.t("rectangleSelect.intersect", { ns: "renderer", defaultValue: "" });
          this.project.textRenderer.renderText(
            text,
            this.transformWorld2View(rectangle.leftBottom).add(new Vector(20, 10)),
            10,
            this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
          );
        }
      } else if (selectMode === "contain") {
        this.project.shapeRenderer.renderRect(
          this.transformWorld2View(rectangle),
          this.project.stageStyleManager.currentStyle.SelectRectangleFill,
          Color.Transparent,
          0,
          Renderer.NODE_ROUNDED_RADIUS,
        );
        this.project.shapeRenderer.renderDashedRect(
          this.transformWorld2View(rectangle),
          Color.Transparent,
          this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
          1,
          Renderer.NODE_ROUNDED_RADIUS,
        );
        // 完全覆盖框选的提示
        if (shouldShowText) {
          const text = i18next.t("rectangleSelect.contain", { ns: "renderer", defaultValue: "" });
          this.project.textRenderer.renderText(
            text,
            this.transformWorld2View(rectangle.leftBottom).add(new Vector(20, 10)),
            10,
            this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
          );
        }
      }
    }
    // if (Stage.selectMachine.isUsing && Stage.selectMachine.selectingRectangle) {
    //   const selectMode = Stage.selectMachine.getSelectMode();
    //   if (selectMode === "intersect") {
    //     this.project.shapeRenderer.renderRect(
    //       Stage.selectMachine.selectingRectangle.transformWorld2View(),
    //       this.project.stageStyleManager.currentStyle.SelectRectangleFill,
    //       this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
    //       1,
    //     );
    //   } else if (selectMode === "contain") {
    //     this.project.shapeRenderer.renderRect(
    //       Stage.selectMachine.selectingRectangle.transformWorld2View(),
    //       this.project.stageStyleManager.currentStyle.SelectRectangleFill,
    //       Color.Transparent,
    //       0,
    //     );
    //     this.project.shapeRenderer.renderCameraShapeBorder(
    //       Stage.selectMachine.selectingRectangle.transformWorld2View(),
    //       this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
    //       1,
    //     );
    //     // 完全覆盖框选的提示
    //     this.project.textRenderer.renderOneLineText(
    //       "完全覆盖框选",
    //       transformWorld2View(Stage.selectMachine.selectingRectangle.leftBottom).add(new Vector(20, 10)),
    //       10,
    //       this.project.stageStyleManager.currentStyle.SelectRectangleBorder,
    //     );
    //   }
    // }
  }
  /** 切割线 */
  private renderCuttingLine() {
    if (this.project.controller.cutting.isUsing && this.project.controller.cutting.cuttingLine) {
      this.project.worldRenderUtils.renderLaser(
        this.project.controller.cutting.cuttingLine.start,
        this.project.controller.cutting.cuttingLine.end,
        2,
        this.project.stageStyleManager.currentStyle.effects.warningShadow,
      );
    }
  }

  /** 手动连接线 */
  private renderConnectingLine() {
    if (this.project.controller.nodeConnection.isUsing) {
      const mouseLocation = this.transformView2World(MouseLocation.vector());
      const connectTargetNode = this.project.controller.nodeConnection.connectToEntity;
      const sourceRectRate = this.project.controller.nodeConnection.getPreviewSourceRectangleRate();

      if (connectTargetNode === null) {
        for (const node of this.project.controller.nodeConnection.connectFromEntities) {
          this.project.edgeRenderer.renderVirtualEdge(node, mouseLocation, sourceRectRate);
        }
      } else {
        // 画一条像吸住了的线
        const targetRectRate = this.project.controller.nodeConnection.getPreviewTargetRectangleRate();
        for (const node of this.project.controller.nodeConnection.connectFromEntities) {
          this.project.edgeRenderer.renderVirtualConfirmedEdge(node, connectTargetNode, sourceRectRate, targetRectRate);
        }
      }

      // 如果悬停在图片上，绘制十字定位标记
      this.renderCrosshairOnHoverImage();

      if (Settings.showDebug) {
        // 调试模式下显示右键连线轨迹
        const points = this.project.controller.nodeConnection
          .getMouseLocationsPoints()
          .map((point) => this.transformWorld2View(point));
        if (points.length > 1) {
          this.project.curveRenderer.renderSolidLineMultiple(
            this.project.controller.nodeConnection
              .getMouseLocationsPoints()
              .map((point) => this.transformWorld2View(point)),
            this.project.stageStyleManager.currentStyle.effects.warningShadow,
            1,
          );
        }
      }
    }
  }

  /**
   * 在悬停的图片上绘制十字定位标记
   * 十字线的长和宽刚好是图片的长和宽，交叉点对准鼠标指针中心
   */
  private renderCrosshairOnHoverImage() {
    const hoverImageNode = this.project.controller.nodeConnection.getHoverImageNode();
    const hoverImageLocation = this.project.controller.nodeConnection.getHoverImageLocation();

    if (!hoverImageNode || !hoverImageLocation) {
      return;
    }

    const rect = hoverImageNode.collisionBox.getRectangle();
    const viewRect = new Rectangle(
      this.transformWorld2View(rect.location),
      rect.size.multiply(this.project.camera.currentScale),
    );

    // 计算鼠标在图片上的精确位置（view坐标）
    const mouseViewLocation = MouseLocation.vector();

    // 十字线颜色
    const crosshairColor = this.project.stageStyleManager.currentStyle.effects.successShadow;
    const lineWidth = 1.5 * this.project.camera.currentScale;

    // 绘制水平线（贯穿整个图片宽度）
    this.project.curveRenderer.renderSolidLine(
      new Vector(viewRect.left, mouseViewLocation.y),
      new Vector(viewRect.right, mouseViewLocation.y),
      crosshairColor,
      lineWidth,
    );

    // 绘制垂直线（贯穿整个图片高度）
    this.project.curveRenderer.renderSolidLine(
      new Vector(mouseViewLocation.x, viewRect.top),
      new Vector(mouseViewLocation.x, viewRect.bottom),
      crosshairColor,
      lineWidth,
    );
  }

  /**
   * 渲染和纯键盘操作相关的功能
   */
  private renderKeyboardOnly() {
    if (this.project.keyboardOnlyGraphEngine.isCreating()) {
      const isHaveEntity = this.project.keyboardOnlyGraphEngine.isTargetLocationHaveEntity();
      for (const node of this.project.stageManager.getTextNodes()) {
        if (node.isSelected) {
          {
            const startLocation = node.rectangle.center;
            const endLocation = this.project.keyboardOnlyGraphEngine.virtualTargetLocation();
            let rate = this.project.keyboardOnlyGraphEngine.getPressTabTimeInterval() / 100;
            rate = Math.min(1, rate);
            const currentLocation = startLocation.add(endLocation.subtract(startLocation).multiply(rate));
            this.project.worldRenderUtils.renderLaser(
              startLocation,
              currentLocation,
              2,
              rate < 1 ? Color.Yellow : isHaveEntity ? Color.Blue : Color.Green,
            );
            if (rate === 1 && !isHaveEntity) {
              this.project.shapeRenderer.renderRectFromCenter(
                this.transformWorld2View(this.project.keyboardOnlyGraphEngine.virtualTargetLocation()),
                120 * this.project.camera.currentScale,
                60 * this.project.camera.currentScale,
                Color.Transparent,
                mixColors(this.project.stageStyleManager.currentStyle.StageObjectBorder, Color.Transparent, 0.5),
                2 * this.project.camera.currentScale,
                Renderer.NODE_ROUNDED_RADIUS,
              );
            }
          }
          let hintText = "松开反引号键完成创建，IJKL 键移动生长位置";
          if (isHaveEntity) {
            hintText = "连接！";
          }
          // 在生成点下方写文字提示
          this.project.textRenderer.renderMultiLineText(
            hintText,
            this.transformWorld2View(
              this.project.keyboardOnlyGraphEngine.virtualTargetLocation().add(new Vector(0, 50)),
            ),
            10 * this.project.camera.currentScale,
            Infinity,
            this.project.stageStyleManager.currentStyle.StageObjectBorder,
          );
        }
      }
    }
  }

  /** 层级移动时，渲染移动指向线 */
  private rendererLayerMovingLine() {
    if (!this.project.controller.layerMoving.isEnabled) {
      return;
    }
    // 有alt
    if (!this.project.controller.pressingKeySet.has("alt")) {
      return;
    }
    // 有alt且仅按下了alt键
    if (this.project.controller.pressingKeySet.size !== 1) {
      return;
    }
    if (this.project.stageManager.getSelectedEntities().length === 0) {
      return;
    }

    const boundingRectangle = Rectangle.getBoundingRectangle(
      this.project.stageManager.getSelectedEntities().map((entity) => {
        return entity.collisionBox.getRectangle();
      }),
    );
    const targetBoundingRectangle = new Rectangle(
      boundingRectangle.location.add(this.project.controller.mouseLocation.subtract(boundingRectangle.location)),
      boundingRectangle.size.clone(),
    );
    const targetSections = this.project.sectionMethods.getSectionsByInnerLocation(
      this.project.controller.mouseLocation,
    );
    for (const targetSection of targetSections) {
      const sectionAndSelectedBoundingRectagnle = Rectangle.getBoundingRectangle([
        targetBoundingRectangle,
        targetSection.collisionBox.getRectangle(),
      ]);
      this.project.shapeRenderer.renderDashedRect(
        new Rectangle(
          this.transformWorld2View(sectionAndSelectedBoundingRectagnle.location),
          sectionAndSelectedBoundingRectagnle.size.multiply(this.project.camera.currentScale),
        ),
        Color.Transparent,
        this.project.stageStyleManager.currentStyle.StageObjectBorder.toNewAlpha(0.8),
        2 * this.project.camera.currentScale,
        Renderer.NODE_ROUNDED_RADIUS,
      );
    }

    this.project.shapeRenderer.renderDashedRect(
      new Rectangle(
        this.transformWorld2View(boundingRectangle.location),
        boundingRectangle.size.multiply(this.project.camera.currentScale),
      ),
      Color.Transparent,
      Color.Green.toNewAlpha(0.5),
      2,
      Renderer.NODE_ROUNDED_RADIUS,
    );
    this.project.shapeRenderer.renderDashedRect(
      new Rectangle(
        this.transformWorld2View(targetBoundingRectangle.location),
        targetBoundingRectangle.size.multiply(this.project.camera.currentScale),
      ),
      Color.Transparent,
      Color.Green.toNewAlpha(0.5),
      2,
      Renderer.NODE_ROUNDED_RADIUS,
    );

    this.renderJumpLine(boundingRectangle.leftTop, targetBoundingRectangle.leftTop);
    this.project.textRenderer.renderTextFromCenter(
      "Jump To",
      this.transformWorld2View(this.project.controller.mouseLocation).subtract(new Vector(0, -30)),
      16,
      this.project.stageStyleManager.currentStyle.CollideBoxPreSelected.toSolid(),
    );
  }

  private renderJumpLine(startLocation: Vector, endLocation: Vector) {
    let lineWidth = 8;
    if (this.project.controller.isMouseDown[0]) {
      lineWidth = 16;
    }
    const distance = startLocation.distance(endLocation);
    const height = distance / 2;
    // 影子
    this.project.curveRenderer.renderGradientLine(
      this.transformWorld2View(startLocation),
      this.transformWorld2View(endLocation),
      Color.Transparent,
      new Color(0, 0, 0, 0.2),
      lineWidth * this.project.camera.currentScale,
    );
    this.project.curveRenderer.renderGradientBezierCurve(
      new CubicBezierCurve(
        this.transformWorld2View(startLocation),
        this.transformWorld2View(startLocation.add(new Vector(0, -height))),
        this.transformWorld2View(endLocation.add(new Vector(0, -height))),
        this.transformWorld2View(endLocation),
      ),
      this.project.stageStyleManager.currentStyle.CollideBoxPreSelected.toTransparent(),
      this.project.stageStyleManager.currentStyle.CollideBoxPreSelected.toSolid(),
      lineWidth * this.project.camera.currentScale,
    );
    // 画箭头
    const arrowLen = 10 + distance * 0.01;
    this.project.curveRenderer.renderBezierCurve(
      new CubicBezierCurve(
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation.add(new Vector(-arrowLen, -arrowLen * 2))),
      ),
      this.project.stageStyleManager.currentStyle.CollideBoxPreSelected.toSolid(),
      lineWidth * this.project.camera.currentScale,
    );
    this.project.curveRenderer.renderBezierCurve(
      new CubicBezierCurve(
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation),
        this.transformWorld2View(endLocation.add(new Vector(arrowLen, -arrowLen * 2))),
      ),
      this.project.stageStyleManager.currentStyle.CollideBoxPreSelected.toSolid(),
      lineWidth * this.project.camera.currentScale,
    );
  }

  /** 待删除的节点和边 */
  private renderWarningStageObjects() {
    // 待删除的节点
    for (const node of this.project.controller.cutting.warningEntity) {
      this.project.collisionBoxRenderer.render(
        node.collisionBox,
        this.project.stageStyleManager.currentStyle.effects.warningShadow.toNewAlpha(0.5),
      );
    }
    // 待删除的边
    for (const association of this.project.controller.cutting.warningAssociations) {
      if (
        association instanceof LineEdge &&
        (Settings.lineStyle === "straight" ||
          (Settings.lineStyle === "bezier" && association.source !== association.target))
      )
        continue;
      this.project.collisionBoxRenderer.render(
        association.collisionBox,
        this.project.stageStyleManager.currentStyle.effects.warningShadow.toNewAlpha(0.5),
      );
    }
    for (const section of this.project.controller.cutting.warningSections) {
      this.project.collisionBoxRenderer.render(
        section.collisionBox,
        this.project.stageStyleManager.currentStyle.effects.warningShadow.toNewAlpha(0.5),
      );
    }
  }

  /** 画所有被标签了的节点的特殊装饰物和缩小视野时的直观显示 */
  private renderTags(viewRectangle: Rectangle) {
    for (const tagString of this.project.tags) {
      const tagObject = this.project.stageManager.get(tagString); // 这不成了ON方了？
      if (!tagObject || this.isOverView(viewRectangle, tagObject)) {
        continue;
      }
      const rect = tagObject.collisionBox.getRectangle();
      this.project.shapeRenderer.renderPolygonAndFill(
        [
          this.transformWorld2View(rect.leftTop.add(new Vector(0, 8))),
          this.transformWorld2View(rect.leftCenter.add(new Vector(-15, 0))),
          this.transformWorld2View(rect.leftBottom.add(new Vector(0, -8))),
        ],
        new Color(255, 0, 0, 0.5),
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
        2 * this.project.camera.currentScale,
      );
    }
  }
  private renderEntities(viewRectangle: Rectangle) {
    this.project.entityRenderer.renderAllEntities(viewRectangle);
  }

  private renderEdges(viewRectangle: Rectangle) {
    this.renderedEdges = 0;
    for (const association of this.project.stageManager.getAssociations()) {
      if (this.isOverView(viewRectangle, association)) {
        continue;
      }
      if (this.project.sectionMethods.isAssociationHiddenByBigTitleSection(association)) {
        continue;
      }
      const ctx = this.project.canvas.ctx;
      ctx.save();
      // 连线在图片上方绘制，但不能覆盖端点文本；逐个裁剪也能处理节点重叠。
      for (const entity of association.associationList) {
        if (
          !("clipConnectionToBoundary" in entity) ||
          !entity.clipConnectionToBoundary ||
          ("isHiddenBySectionCollapse" in entity && entity.isHiddenBySectionCollapse)
        )
          continue;
        const rect = this.transformWorld2View(entity.collisionBox.getRectangle());
        ctx.beginPath();
        ctx.rect(0, 0, this.w, this.h);
        ctx.rect(rect.left, rect.top, rect.width, rect.height);
        ctx.clip("evenodd");
      }
      try {
        if (association instanceof MultiTargetUndirectedEdge) {
          this.project.multiTargetUndirectedEdgeRenderer.render(association);
        }
        if (association instanceof LineEdge) {
          this.project.edgeRenderer.renderLineEdge(association);
        }
        if (association instanceof CubicCatmullRomSplineEdge) {
          this.project.edgeRenderer.renderCrEdge(association);
        }
        if (association instanceof ArcEdge) {
          this.project.edgeRenderer.renderArcEdge(association);
        }
      } finally {
        ctx.restore();
      }
      this.renderedEdges++;
    }
  }

  /**
   * 渲染背景
   */
  private renderBackground(rect: Rectangle) {
    const ctx = this.project.canvas.ctx;
    ctx.clearRect(0, 0, this.w, this.h);
    ctx.fillStyle = this.project.stageStyleManager.currentStyle.Background.toNewAlpha(
      Settings.windowBackgroundAlpha,
    ).toString();
    ctx.fillRect(0, 0, this.w, this.h);
    if (Settings.showBackgroundDots) {
      this.project.backgroundRenderer.renderDotBackground(rect);
    }
    if (Settings.showBackgroundHorizontalLines) {
      this.project.backgroundRenderer.renderHorizonBackground(rect);
    }
    if (Settings.showBackgroundVerticalLines) {
      this.project.backgroundRenderer.renderVerticalBackground(rect);
    }
    if (Settings.showBackgroundCartesian) {
      this.project.backgroundRenderer.renderCartesianBackground(rect);
    }
  }

  /**
   * 每次在frameTick最开始的时候调用一次
   */
  private updateFPS(now: number) {
    this.deltaTime = this.frameIndex === 0 ? 0 : (now - this.lastPaintTime) / 1000;
    this.lastPaintTime = now;
    this.frameIndex++;
    this.frameCount++;
    if (now - this.fpsSampleStart >= 1000) {
      this.fps = Math.round((this.frameCount * 1000) / (now - this.fpsSampleStart));
      this.frameCount = 0;
      this.fpsSampleStart = now;
    }
  }

  /** 画debug信息 */
  private renderDebugDetails() {
    if (!Settings.showDebug || isFrame) {
      return;
    }

    const keySequence = KeyBindsUI.getCurrentKeySequence();
    const detailsData = [
      "调试信息已开启，可在设置中关闭，或快捷键关闭",
      `scale: ${this.project.camera.currentScale}`,
      `target: ${this.project.camera.targetScale}`,
      `shake: ${this.project.camera.shakeLocation.toString()}`,
      `location: ${this.project.camera.location.x.toFixed(2)}, ${this.project.camera.location.y.toFixed(2)}`,
      `location: ${this.project.camera.location.x}, ${this.project.camera.location.y}`,
      `speed: ${this.project.camera.speed.x}, ${this.project.camera.speed.y}`,
      `window: ${this.w}x${this.h}`,
      `effect count: ${this.project.effects.effectsCount}`,
      `node count: ${this.project.stageManager.getTextNodes().length}`,
      `edge count: ${this.project.stageManager.getLineEdges().length}`,
      `section count: ${this.project.stageManager.getSections().length}`,
      `pressingKeys: ${this.project.controller.pressingKeysString()}`,
      `keySequence: ${keySequence || "(无)"}`,
      `鼠标按下情况: ${this.project.controller.isMouseDown}`,
      `框选框: ${JSON.stringify(this.project.rectangleSelect.getRectangle())}`,
      `正在切割: ${this.project.controller.cutting.isUsing}`,
      `Stage.warningNodes: ${this.project.controller.cutting.warningEntity.length}`,
      `Stage.warningAssociations: ${this.project.controller.cutting.warningAssociations.length}`,
      `ConnectFromNodes: ${this.project.controller.nodeConnection.connectFromEntities}`,
      `lastSelectedNode: ${this.project.controller.lastSelectedEntityUUID.size}`,
      `粘贴板: ${this.project.copyEngine ? "存在" : "undefined"}`,
      `fps: ${this.fps}`,
      `delta: ${this.deltaTime.toFixed(2)}`,
      `uri: ${decodeURI(this.project.uri.toString())}`,
      `isEnableEntityCollision: ${Settings.isEnableEntityCollision}`,
    ];
    for (const [k, v] of Object.entries(this.timings)) {
      detailsData.push(`render time:${k}: ${v.toFixed(2)}`);
    }
    for (const [index, line] of detailsData.entries()) {
      this.project.textRenderer.renderTempText(
        line,
        new Vector(10, 80 + index * 15),
        12,
        this.project.stageStyleManager.currentStyle.DetailsDebugText,
      );
    }
  }

  /**
   * 渲染左下角的文字
   * @returns
   */
  private renderSpecialKeys() {
    if (this.project.controller.pressingKeySet.size === 0) {
      return;
    }

    const margin = 10;
    let x = margin;
    const fontSize = 30;

    for (let key of this.project.controller.pressingKeySet) {
      if (key === " ") {
        key = "␣";
      }
      const textLocation = new Vector(x, this.h - 100);
      this.project.textRenderer.renderText(
        key,
        textLocation,
        fontSize,
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
      );
      const textSize = getTextSize(key, fontSize);
      x += textSize.x + margin;
    }
  }

  /**
   * 将世界坐标转换为视野坐标 (渲染经常用)
   * 可以画图推理出
   * renderLocation + viewLocation = worldLocation
   * 所以
   * viewLocation = worldLocation - renderLocation
   * 但viewLocation是左上角，还要再平移一下
   * @param worldLocation
   * @returns
   */
  transformWorld2View(location: Vector): Vector;
  transformWorld2View(rectangle: Rectangle): Rectangle;
  transformWorld2View(arg1: Vector | Rectangle): Vector | Rectangle {
    if (arg1 instanceof Rectangle) {
      return new Rectangle(
        this.transformWorld2View(arg1.location),
        arg1.size.multiply(this.project.camera.currentScale),
      );
    }
    if (arg1 instanceof Vector) {
      return arg1
        .subtract(this.project.camera.location)
        .multiply(this.project.camera.currentScale)
        .add(new Vector(this.w / 2, this.h / 2))
        .add(this.project.camera.shakeLocation);
    }
    return arg1;
  }

  /**
   * 将视野坐标转换为世界坐标 (处理鼠标点击事件用)
   * 上一个函数的相反，就把上一个顺序倒着来就行了
   * worldLocation = viewLocation + renderLocation
   * @param viewLocation
   * @returns
   */
  transformView2World(location: Vector): Vector;
  transformView2World(rectangle: Rectangle): Rectangle;
  transformView2World(arg1: Vector | Rectangle): Vector | Rectangle {
    if (arg1 instanceof Rectangle) {
      return new Rectangle(this.transformView2World(arg1.location), this.transformView2World(arg1.size));
    }
    if (arg1 instanceof Vector) {
      return arg1
        .subtract(this.project.camera.shakeLocation)
        .subtract(new Vector(this.w / 2, this.h / 2))
        .multiply(1 / this.project.camera.currentScale)
        .add(this.project.camera.location);
    }
    return arg1;
  }

  /**
   * 获取摄像机视野范围内所覆盖住的世界范围矩形
   * 返回的矩形是世界坐标下的矩形
   */
  getCoverWorldRectangle(): Rectangle {
    const size = new Vector(this.w / this.project.camera.currentScale, this.h / this.project.camera.currentScale);
    return new Rectangle(this.project.camera.location.subtract(size.divide(2)), size);
  }
}
