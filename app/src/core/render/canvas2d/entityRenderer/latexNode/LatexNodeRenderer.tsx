import { Project, service } from "@/core/Project";
import { Settings } from "@/core/service/Settings";
import { Renderer } from "@/core/render/canvas2d/renderer";
import { LatexNode } from "@/core/stage/stageObject/entity/LatexNode";
import { Color, Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import i18next from "i18next";

/**
 * 渲染 LaTeX 公式节点
 */
@service("latexNodeRenderer")
export class LatexNodeRenderer {
  constructor(private readonly project: Project) {}

  /**
   * 计算节点当前应显示的公式颜色：
   *  - node.color 透明（alpha === 0）→ 跟随主题边框色（StageObjectBorder）
   *  - 否则 → 使用用户自定义的 node.color
   * 返回 CSS 颜色以便按主题重新生成公式图片。
   */
  private getTargetColorCss(node: LatexNode): string {
    const themeColor = this.project.stageStyleManager.currentStyle.StageObjectBorder.clone();
    const displayColor = node.color.a === 0 ? themeColor : node.color;
    return displayColor.toString();
  }

  render(node: LatexNode) {
    const exportImages = this.project.renderer.latexForExport;
    if (exportImages) {
      const latex = exportImages.get(node);
      if (!latex) throw new Error(i18next.t("latexEditor.exportChanged", { ns: "common" }));
      const position = this.project.renderer.transformWorld2View(node.rectangle.location);
      this.project.imageRenderer.renderImageElement(latex.image, position, latex.scale);
      return;
    }
    const readable =
      Renderer.FONT_SIZE * node.getScale() * this.project.camera.currentScale >
      Settings.ignoreTextNodeTextRenderLessThanFontSize;
    if (readable) {
      node.touchRender();
      void node.ensureRendered(this.getTargetColorCss(node));
    }
    const worldRect = node.collisionBox.getRectangle();
    const viewLocation = this.project.renderer.transformWorld2View(worldRect.location);
    const scale = this.project.camera.currentScale;

    if (node.state === "loading") {
      // 加载中：渲染灰色占位框 + 文字
      const placeholderSize = new Vector(200 * scale, 60 * scale);
      this.project.shapeRenderer.renderRect(
        new Rectangle(viewLocation, placeholderSize),
        new Color(128, 128, 128, 0.1),
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
        1 * scale,
        Renderer.NODE_ROUNDED_RADIUS,
      );
      this.project.textRenderer.renderTextFromCenter(
        "渲染中...",
        viewLocation.add(placeholderSize.multiply(0.5)),
        14 * scale,
        this.project.stageStyleManager.currentStyle.StageObjectBorder,
      );
    } else if (node.state === "error") {
      // 错误：渲染红色占位框 + 错误提示
      const errorSize =
        worldRect.size.x > 0 && worldRect.size.y > 0
          ? worldRect.size.multiply(scale)
          : new Vector(200 * scale, 60 * scale);
      this.project.shapeRenderer.renderRect(
        new Rectangle(viewLocation, errorSize),
        new Color(255, 0, 0, 0.1),
        new Color(255, 80, 80, 0.8),
        1 * scale,
        Renderer.NODE_ROUNDED_RADIUS,
      );
      this.project.textRenderer.renderTextFromCenter(
        "LaTeX 渲染错误",
        viewLocation.add(errorSize.multiply(0.5)),
        14 * scale,
        new Color(255, 80, 80),
      );
    } else if (node.state === "success") {
      // 成功：渲染公式图片
      // renderImageElement 的 scale 参数：最终宽度 = image.width * scale * camera.currentScale
      // 所以传入 node.getScale()，即 2^(fontScaleLevel/2)
      this.project.imageRenderer.renderImageElement(node.image, viewLocation, node.getScale());
    }

    // 渲染选中框（在图片上方）
    if (node.isSelected) {
      this.project.collisionBoxRenderer.render(
        node.collisionBox,
        this.project.stageStyleManager.currentStyle.CollideBoxSelected,
      );
    }
  }
}
