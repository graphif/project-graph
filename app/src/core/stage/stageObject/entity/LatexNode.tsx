import { Project } from "@/core/Project";
import { Renderer } from "@/core/render/canvas2d/renderer";
import { Settings } from "@/core/service/Settings";
import { ConnectableEntity } from "@/core/stage/stageObject/abstract/ConnectableEntity";
import { CollisionBox } from "@/core/stage/stageObject/collisionBox/collisionBox";
import { Color, Vector } from "@graphif/data-structures";
import { id, passExtraAtArg1, passObject, serializable } from "@graphif/serializer";
import { Rectangle } from "@graphif/shapes";
import { toast } from "sonner";
import { resolveFontFamily } from "@/utils/font";
import { renderLatexSvgImage, waitForLatex } from "@/utils/latexRendering";
import i18next from "i18next";

/**
 * LaTeX 公式节点
 *
 * 将 LaTeX 字符串渲染为公式图片显示在舞台上。
 * 持久化只存储 LaTeX 字符串，SVG 渲染结果在运行时动态生成。
 * 缩放方式与文本节点一致，使用 fontScaleLevel 指数缩放。
 */
@passExtraAtArg1
@passObject
export class LatexNode extends ConnectableEntity {
  @id
  @serializable
  uuid: string;

  /**
   * LaTeX 源代码字符串（不含 $ 符号），如 "E=mc^2"
   */
  @serializable
  latexSource: string;

  @serializable
  public collisionBox: CollisionBox;

  @serializable
  color: Color = Color.Transparent;

  /**
   * 字体缩放级别，与 TextNode 一致
   * 公式大小缩放公式：scale = 2^(fontScaleLevel / 2)
   */
  @serializable
  public fontScaleLevel: number = 0;

  isHiddenBySectionCollapse: boolean = false;

  // ── 运行时状态（不序列化）──────────────────────────────────
  /** 渲染结果图片 */
  image: HTMLImageElement = new Image();
  /** 渲染后 SVG 的原始像素尺寸 */
  svgOriginalSize: Vector = Vector.getZero();
  /** 渲染状态 */
  state: "loading" | "success" | "error" = "loading";
  private renderRequest?: {
    source: string;
    preamble: string;
    fontSetting: string;
    color: string;
    controller: AbortController;
    pending?: Promise<void>;
  };
  private renderError?: unknown;
  private exportUsers = 0;
  private lastVisible = 0;
  private releaseTimer?: number;

  public touchRender() {
    this.lastVisible = performance.now();
    this.scheduleRelease();
  }

  private scheduleRelease() {
    if (this.releaseTimer !== undefined) return;
    this.releaseTimer = window.setTimeout(
      () => {
        this.releaseTimer = undefined;
        const visible =
          this.project.canvas.element.isConnected &&
          !this.isHiddenBySectionCollapse &&
          Renderer.FONT_SIZE * this.getScale() * this.project.camera.currentScale >
            Settings.ignoreTextNodeTextRenderLessThanFontSize &&
          !this.project.renderer.isOverView(this.project.renderer.getCoverWorldRectangle(), this);
        if (
          !visible &&
          !this.exportUsers &&
          (this.state === "loading" || performance.now() - this.lastVisible >= 15000)
        ) {
          this.releaseRender();
        } else if (this.renderRequest) {
          this.scheduleRelease();
        }
      },
      this.state === "loading" ? 180 : 2000,
    );
  }

  public releaseRender() {
    if (this.exportUsers) return;
    window.clearTimeout(this.releaseTimer);
    this.releaseTimer = undefined;
    const request = this.renderRequest;
    this.renderRequest = undefined;
    request?.controller.abort();
    this.image = new Image();
    this.renderError = undefined;
    this.state = "loading";
  }

  dispose() {
    this.exportUsers = 0;
    this.releaseRender();
  }

  /** 节点是否被选中 */
  _isSelected: boolean = false;

  get isSelected() {
    return this._isSelected;
  }

  set isSelected(value: boolean) {
    this._isSelected = value;
  }

  get rectangle(): Rectangle {
    return this.collisionBox.shapes[0] as Rectangle;
  }

  public get geometryCenter(): Vector {
    return this.collisionBox.getRectangle().center;
  }

  constructor(
    protected readonly project: Project,
    {
      uuid = crypto.randomUUID(),
      details = [],
      latexSource = "",
      collisionBox = new CollisionBox([new Rectangle(Vector.getZero(), Vector.getZero())]),
      color = Color.Transparent.clone(),
      fontScaleLevel = 0,
    }: {
      uuid?: string;
      details?: any;
      latexSource?: string;
      collisionBox?: CollisionBox;
      color?: Color;
      fontScaleLevel?: number;
    },
  ) {
    super();
    this.uuid = uuid;
    this.latexSource = latexSource;
    this.details = details;
    this.collisionBox = collisionBox;
    this.color = color;
    this.fontScaleLevel = fontScaleLevel;
  }

  /**
   * 获取当前缩放倍数
   * 公式：2^(fontScaleLevel / 2)
   */
  public getScale(): number {
    return Math.pow(2, this.fontScaleLevel / 2);
  }

  /**
   * 放大字体（增加 fontScaleLevel）
   */
  public increaseFontSize(anchorRate?: Vector): void {
    this.fontScaleLevel++;
    this.updateCollisionBoxByScale(anchorRate);
  }

  /**
   * 缩小字体（减少 fontScaleLevel）
   */
  public decreaseFontSize(anchorRate?: Vector): void {
    this.fontScaleLevel--;
    this.updateCollisionBoxByScale(anchorRate);
  }

  /**
   * 根据当前 fontScaleLevel 更新碰撞箱大小
   */
  private updateCollisionBoxByScale(anchorRate?: Vector): void {
    if (this.svgOriginalSize.x === 0 || this.svgOriginalSize.y === 0) return;
    const scale = this.getScale();
    const oldRect = this.rectangle.clone();
    const newSize = this.svgOriginalSize.multiply(scale);
    this.collisionBox.shapes[0] = new Rectangle(this.rectangle.location.clone(), newSize);
    if (anchorRate) {
      this._adjustLocationToKeepAnchor(oldRect, anchorRate);
    }
  }

  private _adjustLocationToKeepAnchor(oldRect: Rectangle, anchorRate: Vector): void {
    const newSize = this.rectangle.size;
    const locationDelta = new Vector(
      (oldRect.size.x - newSize.x) * anchorRate.x,
      (oldRect.size.y - newSize.y) * anchorRate.y,
    );
    this.moveTo(oldRect.location.clone().add(locationDelta));
  }

  public async updateLatex(newLatex: string): Promise<void> {
    this.latexSource = newLatex;
    const color = this.color.a === 0 ? this.project.stageStyleManager.currentStyle.StageObjectBorder : this.color;
    await this.ensureRendered(color.toString());
  }

  public ensureRendered(color: string) {
    const source = this.latexSource;
    const preamble = Settings.latexPreamble;
    const fontSetting = Settings.defaultFontFamily;
    if (
      this.renderRequest?.source === source &&
      this.renderRequest.preamble === preamble &&
      this.renderRequest.fontSetting === fontSetting &&
      this.renderRequest.color === color
    )
      return this.renderRequest.pending;

    this.renderRequest?.controller.abort();
    const request: NonNullable<LatexNode["renderRequest"]> = {
      source,
      preamble,
      fontSetting,
      color,
      controller: new AbortController(),
    };
    this.renderRequest = request;
    this.scheduleRelease();
    this.renderError = undefined;
    this.state = source.trim() ? "loading" : "error";
    if (source.trim()) {
      request.pending = this.renderImage(request);
      return request.pending;
    }
  }

  public async prepareLatexImage(signal: AbortSignal) {
    signal.throwIfAborted();
    const color = this.color.a === 0 ? this.project.stageStyleManager.currentStyle.StageObjectBorder : this.color;
    if (this.state === "error") this.renderRequest = undefined;
    const pending = this.ensureRendered(color.toString());
    const request = this.renderRequest;
    this.exportUsers++;
    try {
      if (pending) await waitForLatex(pending, signal);
    } finally {
      this.exportUsers--;
    }
    signal.throwIfAborted();
    if (request !== this.renderRequest || request?.source !== this.latexSource) {
      throw new Error(i18next.t("latexEditor.exportChanged", { ns: "common" }));
    }
    if (this.state !== "success") {
      throw this.renderError ?? new Error(i18next.t("latexEditor.renderFailed", { ns: "common" }));
    }
    return { image: this.image, scale: this.getScale() };
  }

  private async renderImage(request: NonNullable<LatexNode["renderRequest"]>) {
    try {
      const { source, preamble, color, controller } = request;
      const image = await renderLatexSvgImage(
        {
          source,
          preamble,
          color,
          kind: "formula",
          fontSize: Renderer.FONT_SIZE,
          fontFamily: resolveFontFamily(),
        },
        controller.signal,
      );
      if (this.renderRequest !== request || controller.signal.aborted) return;
      this.svgOriginalSize = new Vector(image.width, image.height);
      this.image = image;
      this.updateCollisionBoxByScale();
      this.updateFatherSectionByMove();
      this.state = "success";
    } catch (error) {
      if (this.renderRequest !== request) return;
      if (request.controller.signal.aborted) return;
      this.renderError = error;
      this.state = "error";
      toast.error(`LaTeX 渲染失败：${String(error)}`);
    } finally {
      if (this.renderRequest === request) this.project.renderer.requestRedraw();
    }
  }

  move(delta: Vector): void {
    const newRectangle = this.collisionBox.getRectangle().clone();
    newRectangle.location = newRectangle.location.add(delta);
    this.collisionBox.shapes[0] = newRectangle;
    this.updateFatherSectionByMove();
  }

  moveTo(location: Vector): void {
    const newRectangle = this.collisionBox.getRectangle().clone();
    newRectangle.location = location.clone();
    this.collisionBox.shapes[0] = newRectangle;
    this.updateFatherSectionByMove();
  }
}
