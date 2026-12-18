// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import type { Project } from "@/core/Project";
import { Color } from "@graphif/data-structures";

vi.mock("@/core/Project", () => ({ Project: class {} }));
vi.mock("@/core/render/canvas2d/renderer", () => ({ Renderer: { FONT_SIZE: 32 } }));
vi.mock("@/core/service/Settings", () => ({
  Settings: { latexPreamble: "", defaultFontFamily: "sans-serif", ignoreTextNodeTextRenderLessThanFontSize: 5 },
}));
vi.mock("@/core/stage/stageObject/abstract/ConnectableEntity", () => ({
  ConnectableEntity: class {
    updateFatherSectionByMove() {}
  },
}));
vi.mock("@/utils/font", () => ({ resolveFontFamily: () => "sans-serif" }));
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));
vi.mock("@/utils/latexRendering", async () => {
  const actual = await vi.importActual<typeof import("@/utils/latexRendering")>("@/utils/latexRendering");
  return { ...actual, renderLatexSvgImage: vi.fn() };
});

import { renderLatexSvgImage } from "@/utils/latexRendering";
import { LatexNode } from "./LatexNode";
import { toast } from "sonner";

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

function fixture() {
  const isOverView = vi.fn(() => false);
  const project = {
    camera: { currentScale: 1 },
    canvas: { element: { isConnected: true } },
    renderer: { requestRedraw: vi.fn(), getCoverWorldRectangle: vi.fn(), isOverView },
    stageStyleManager: { currentStyle: { StageObjectBorder: Color.Black } },
  };
  const node = new LatexNode(project as unknown as Project, { latexSource: "x" });
  return { node, isOverView };
}

it("defers startup, cancels offscreen work, retries on return and releases cold SVG without changing geometry", async () => {
  vi.useFakeTimers();
  let signal: AbortSignal | undefined;
  vi.mocked(renderLatexSvgImage).mockImplementation((_options, received) => {
    signal = received;
    return new Promise((_resolve, reject) => received?.addEventListener("abort", () => reject(received.reason)));
  });
  const { node, isOverView } = fixture();
  expect(renderLatexSvgImage).not.toHaveBeenCalled();
  node.touchRender();
  const pending = node.ensureRendered("#000");
  isOverView.mockReturnValue(true);
  await vi.advanceTimersByTimeAsync(200);
  await pending;
  expect(signal?.aborted).toBe(true);
  expect(toast.error).not.toHaveBeenCalled();
  isOverView.mockReturnValue(false);
  const image = Object.assign(new Image(), { width: 120, height: 40 });
  vi.mocked(renderLatexSvgImage).mockResolvedValue(image);
  node.touchRender();
  await node.ensureRendered("#000");
  expect(node.image).toBe(image);
  const rectangle = node.rectangle;
  isOverView.mockReturnValue(true);
  await vi.advanceTimersByTimeAsync(17000);
  expect(node.image).not.toBe(image);
  expect(node.rectangle).toBe(rectangle);
  expect(node.state).toBe("loading");
  node.dispose();
});

it("keeps an offscreen export alive until its formula is ready", async () => {
  vi.useFakeTimers();
  let complete!: (image: HTMLImageElement) => void;
  vi.mocked(renderLatexSvgImage).mockImplementation(
    () =>
      new Promise((resolve) => {
        complete = resolve;
      }),
  );
  const { node, isOverView } = fixture();
  isOverView.mockReturnValue(true);
  const result = node.prepareLatexImage(new AbortController().signal);
  await vi.advanceTimersByTimeAsync(1000);
  const image = Object.assign(new Image(), { width: 100, height: 20 });
  complete(image);
  await expect(result).resolves.toMatchObject({ image });
  expect(node.state).toBe("success");
  node.dispose();
});
