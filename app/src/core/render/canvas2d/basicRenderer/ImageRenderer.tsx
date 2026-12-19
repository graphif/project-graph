import { Project, service } from "@/core/Project";
import { superellipseRect } from "@/utils/superellipse";
import { Vector } from "@graphif/data-structures";

/**
 * 图片渲染器
 * 基于View坐标系
 */
@service("imageRenderer")
export class ImageRenderer {
  private readonly previews = new Map<ImageBitmap, ImageBitmap>();
  private readonly pending = new Set<ImageBitmap>();
  private readonly evicted = new WeakSet<ImageBitmap>();
  private previewBytes = 0;
  private disposed = false;

  dispose() {
    this.disposed = true;
    for (const preview of this.previews.values()) preview.close();
    this.previews.clear();
  }

  private overviewImage(source: ImageBitmap, scale: number) {
    const displaySize =
      Math.max(source.width, source.height) * scale * this.project.camera.currentScale * (window.devicePixelRatio || 1);
    if (displaySize > 256 || Math.max(source.width, source.height) <= 512) return source;
    const cached = this.previews.get(source);
    if (cached) {
      this.previews.delete(source);
      this.previews.set(source, cached);
      return cached;
    }
    if (!this.disposed && !this.evicted.has(source) && this.pending.size < 2 && !this.pending.has(source)) {
      this.pending.add(source);
      const ratio = 512 / Math.max(source.width, source.height);
      void createImageBitmap(source, {
        resizeWidth: Math.max(1, Math.round(source.width * ratio)),
        resizeHeight: Math.max(1, Math.round(source.height * ratio)),
        resizeQuality: "medium",
      }).then(
        (preview) => {
          this.pending.delete(source);
          if (this.disposed) {
            preview.close();
            return;
          }
          const bytes = preview.width * preview.height * 4;
          while (this.previewBytes + bytes > 8 * 1024 * 1024 || this.previews.size >= 32) {
            const oldest = this.previews.entries().next().value;
            if (!oldest) break;
            this.previewBytes -= oldest[1].width * oldest[1].height * 4;
            oldest[1].close();
            this.evicted.add(oldest[0]);
            this.previews.delete(oldest[0]);
          }
          this.previews.set(source, preview);
          this.previewBytes += bytes;
          this.project.renderer.requestRedraw();
        },
        (error: unknown) => {
          this.pending.delete(source);
          window.dispatchEvent(new ErrorEvent("error", { error }));
        },
      );
    }
    return source;
  }

  constructor(private readonly project: Project) {}

  /**
   * 根据图片HTML元素来渲染图片到canvas指定位置
   * @param imageElement
   * @param location 图片左上角位置
   * @param scale 1 表示正常，0.5 表示缩小一半，2 表示放大两倍
   */
  renderImageElement(
    source: Exclude<CanvasImageSource, VideoFrame | SVGElement>,
    location: Vector,
    scale: number = 1 / (window.devicePixelRatio || 1),
    radius: number = 0,
  ) {
    const ctx = this.project.canvas.ctx;
    const image =
      !this.project.renderer.latexForExport && typeof ImageBitmap !== "undefined" && source instanceof ImageBitmap
        ? this.overviewImage(source, scale)
        : source;
    if (radius > 0) {
      ctx.save();
      ctx.beginPath();
      superellipseRect(
        ctx,
        location.x,
        location.y,
        source.width * scale * this.project.camera.currentScale,
        source.height * scale * this.project.camera.currentScale,
        radius,
      );
      ctx.clip();
    }
    try {
      this.project.canvas.ctx.drawImage(
        image,
        location.x,
        location.y,
        source.width * scale * this.project.camera.currentScale,
        source.height * scale * this.project.camera.currentScale,
      );
    } finally {
      if (radius > 0) ctx.restore();
    }
  }

  /**
   * 根据ImageBitmap来渲染图片到canvas指定位置
   * @param bitmap ImageBitmap对象
   * @param location 图片左上角位置
   * @param scale 1 表示正常，0.5 表示缩小一半，2 表示放大两倍
   */
  renderImageBitmap(
    bitmap: ImageBitmap | undefined,
    location: Vector,
    scale: number = 1 / (window.devicePixelRatio || 1),
    radius: number = 0,
  ) {
    if (!bitmap) {
      return;
    }
    this.renderImageElement(bitmap, location, scale, radius);
  }
}
