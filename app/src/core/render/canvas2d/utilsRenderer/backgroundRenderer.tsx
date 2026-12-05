import { Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import { Project, service } from "@/core/Project";

@service("backgroundRenderer")
export class BackgroundRenderer {
  private dotPaths?: { geometry: number[]; normal: Path2D; axis: Path2D };

  constructor(private readonly project: Project) {}

  /**
   * 画洞洞板式的背景
   * @param ctx
   * @param width
   * @param height
   */
  renderDotBackground(viewRect: Rectangle) {
    const gridColor = this.project.stageStyleManager.currentStyle.GridNormal;
    const axisColor = this.project.stageStyleManager.currentStyle.GridHeavy;
    const { location, currentScale, shakeLocation } = this.project.camera;
    const { w, h } = this.project.renderer;
    const geometry = [
      viewRect.left,
      viewRect.top,
      viewRect.right,
      viewRect.bottom,
      location.x,
      location.y,
      currentScale,
      w,
      h,
      shakeLocation.x,
      shakeLocation.y,
    ];
    const previous = this.dotPaths;
    let paths = previous;
    if (!paths || geometry.some((value, i) => value !== previous?.geometry[i])) {
      const normal = new Path2D();
      const axis = new Path2D();
      const currentGap = this.getCurrentGap();
      const xPositions = [...this.getLocationXIterator(viewRect, currentGap)].map((x) => ({
        viewX: (x - location.x) * currentScale + w / 2 + shakeLocation.x,
        onAxis: x === 0,
      }));

      for (const y of this.getLocationYIterator(viewRect, currentGap)) {
        const viewY = (y - location.y) * currentScale + h / 2 + shakeLocation.y;
        for (const { viewX, onAxis } of xPositions) {
          const isAxisDot = onAxis || y === 0;
          const radius = isAxisDot ? 1.5 : 1;
          const path = isAxisDot ? axis : normal;
          path.moveTo(viewX + radius, viewY);
          path.arc(viewX, viewY, radius, 0, 2 * Math.PI);
        }
      }
      paths = { geometry, normal, axis };
      this.dotPaths = paths;
    }

    const ctx = this.project.canvas.ctx;
    ctx.fillStyle = gridColor.toString();
    ctx.fill(paths.normal);
    ctx.fillStyle = axisColor.toString();
    ctx.fill(paths.axis);
  }

  /**
   * 水平线条式的背景
   */
  renderHorizonBackground(viewRect: Rectangle) {
    const currentGap = this.getCurrentGap();
    const gridColor = this.project.stageStyleManager.currentStyle.GridNormal;
    const mainColor = this.project.stageStyleManager.currentStyle.GridHeavy;

    // 画横线
    for (const y of this.getLocationYIterator(viewRect, currentGap)) {
      const lineStartLocation = new Vector(viewRect.left, y);
      const lineEndLocation = new Vector(viewRect.right, y);

      this.project.curveRenderer.renderSolidLine(
        this.project.renderer.transformWorld2View(lineStartLocation),
        this.project.renderer.transformWorld2View(lineEndLocation),
        y === 0 ? mainColor : gridColor,
        0.2,
      );
    }
  }

  /**
   * 垂直线条式的背景
   */
  renderVerticalBackground(viewRect: Rectangle) {
    const currentGap = this.getCurrentGap();
    const gridColor = this.project.stageStyleManager.currentStyle.GridNormal;
    const mainColor = this.project.stageStyleManager.currentStyle.GridHeavy;

    // 画竖线
    for (const x of this.getLocationXIterator(viewRect, currentGap)) {
      const lineStartLocation = new Vector(x, viewRect.top);
      const lineEndLocation = new Vector(x, viewRect.bottom);
      this.project.curveRenderer.renderSolidLine(
        this.project.renderer.transformWorld2View(lineStartLocation),
        this.project.renderer.transformWorld2View(lineEndLocation),
        x === 0 ? mainColor : gridColor,
        0.2,
      );
    }
  }

  /**
   * 平面直角坐标系背景
   * 只画一个十字坐标
   */
  renderCartesianBackground(viewRect: Rectangle) {
    // x轴
    this.project.curveRenderer.renderSolidLine(
      this.project.renderer.transformWorld2View(new Vector(viewRect.left, 0)),
      this.project.renderer.transformWorld2View(new Vector(viewRect.right, 0)),
      this.project.stageStyleManager.currentStyle.GridNormal,
      1,
    );
    // y轴
    this.project.curveRenderer.renderSolidLine(
      this.project.renderer.transformWorld2View(new Vector(0, viewRect.top)),
      this.project.renderer.transformWorld2View(new Vector(0, viewRect.bottom)),
      this.project.stageStyleManager.currentStyle.GridNormal,
      1,
    );
    const currentGap = this.getCurrentGap();
    // 画x轴上的刻度
    for (const x of this.getLocationXIterator(viewRect, currentGap)) {
      const renderLocation = this.project.renderer.transformWorld2View(new Vector(x, 0));
      renderLocation.y = Math.max(renderLocation.y, 0);
      renderLocation.y = Math.min(renderLocation.y, this.project.renderer.h - 10);
      this.project.textRenderer.renderText(
        `${x}`,
        renderLocation,
        10,
        this.project.stageStyleManager.currentStyle.GridNormal,
      );
    }
    // 画y轴上的刻度
    for (const y of this.getLocationYIterator(viewRect, currentGap)) {
      const renderLocation = this.project.renderer.transformWorld2View(new Vector(0, y));
      renderLocation.x = Math.max(renderLocation.x, 0);
      renderLocation.x = Math.min(renderLocation.x, this.project.renderer.w - 40);
      this.project.textRenderer.renderText(
        `${y}`,
        renderLocation,
        10,
        this.project.stageStyleManager.currentStyle.GridNormal,
      );
    }
  }

  getCurrentGap(): number {
    const gap = 50;
    let currentGap = gap;
    if (this.project.camera.currentScale < 1) {
      while (currentGap * this.project.camera.currentScale < gap - 1) {
        currentGap *= 2;
      }
    }
    return currentGap;
  }

  *getLocationXIterator(viewRect: Rectangle, currentGap: number): IterableIterator<number> {
    let xStart = viewRect.location.x - (viewRect.location.x % currentGap);
    while (xStart < viewRect.right) {
      yield xStart;
      xStart += currentGap;
    }
  }

  *getLocationYIterator(viewRect: Rectangle, currentGap: number): IterableIterator<number> {
    let yStart = viewRect.location.y - (viewRect.location.y % currentGap);
    while (yStart < viewRect.bottom) {
      yield yStart;
      yStart += currentGap;
    }
  }
}
