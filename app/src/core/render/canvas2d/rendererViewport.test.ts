// @vitest-environment jsdom

import { afterEach, expect, it, vi } from "vitest";
import { Color, Vector } from "@graphif/data-structures";
import type { Project } from "@/core/Project";

vi.mock("@/core/Project", () => ({ Project: class {}, service: () => (value: unknown) => value }));
vi.mock("@/core/service/Settings", () => ({ Settings: { antialiasing: "high", windowBackgroundAlpha: 1 } }));
vi.mock("@/core/service/controlService/MouseLocation", () => ({ MouseLocation: { vector: vi.fn() } }));
vi.mock("@/core/service/controlService/shortcutKeysEngine/KeyBindsUI", () => ({ KeyBindsUI: {} }));
vi.mock("@/core/service/mediaPlaybackService/MediaPlaybackManager", () => ({
  MediaPlaybackManager: { isPlayingIn: () => false },
}));
vi.mock("@/core/stage/stageObject/abstract/StageObject", () => ({ StageObject: class {} }));
vi.mock("@/core/stage/stageObject/association/ArcEdge", () => ({ ArcEdge: class {} }));
vi.mock("@/core/stage/stageObject/association/CubicCatmullRomSplineEdge", () => ({
  CubicCatmullRomSplineEdge: class {},
}));
vi.mock("@/core/stage/stageObject/association/LineEdge", () => ({ LineEdge: class {} }));
vi.mock("@/core/stage/stageObject/association/MutiTargetUndirectedEdge", () => ({
  MultiTargetUndirectedEdge: class {},
}));
vi.mock("@/utils/font", () => ({ getTextSize: vi.fn() }));
vi.mock("@/utils/platform", () => ({ isFrame: false, isMac: false }));
vi.mock("./utilsRenderer/globalMaskRenderer", () => ({ GlobalMaskRenderer: { renderMask: vi.fn() } }));

import { Renderer } from "./renderer";

function drawingContext() {
  return { setTransform: vi.fn(), clearRect: vi.fn(), fillRect: vi.fn() };
}

function fixture() {
  const live = document.createElement("canvas");
  const ctx = drawingContext();
  const canvas = { element: live, ctx };
  const camera = {
    location: new Vector(200, 80),
    currentScale: 0.16,
    targetScale: 0.16,
    shakeLocation: new Vector(8, -5),
  };
  const renderer = new Renderer({
    on: vi.fn(),
    canvas,
    camera,
    effects: { effectsCount: 0 },
    contentSearch: { searchResultNodes: [] },
    controller: { lastManipulateTime: -Infinity },
    stageStyleManager: { currentStyle: { Background: new Color(24, 24, 24, 1) } },
  } as unknown as Project);
  const drawing = renderer as unknown as { renderMainStageElements: () => void; renderViewElements: () => void };
  const draw = vi.spyOn(drawing, "renderMainStageElements").mockImplementation(() => {});
  vi.spyOn(drawing, "renderViewElements").mockImplementation(() => {});
  return { live, ctx, canvas, camera, renderer, draw };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("repairs a reset drawing surface at 200% DPI and fills the whole viewport", () => {
  vi.stubGlobal("devicePixelRatio", 2);
  const { live, ctx, renderer } = fixture();
  renderer.resizeWindow(1368, 872);
  live.width = 1368;
  live.height = 872;
  renderer.tick();

  expect([live.width, live.height]).toEqual([2736, 1744]);
  expect(ctx.setTransform).toHaveBeenLastCalledWith(2, 0, 0, 2, 0, 0);
  expect(ctx.clearRect).toHaveBeenLastCalledWith(0, 0, 1368, 872);
  expect(ctx.fillRect).toHaveBeenLastCalledWith(0, 0, 1368, 872);
  vi.stubGlobal("devicePixelRatio", 1.25);
  renderer.tick();
  expect([live.width, live.height]).toEqual([1710, 1090]);
  expect(ctx.setTransform).toHaveBeenLastCalledWith(1.25, 0, 0, 1.25, 0, 0);
});

it("waits for context restoration without clearing or consuming the pending redraw", () => {
  const { ctx, renderer, draw } = fixture();
  renderer.resizeWindow(800, 600);
  const lost = vi.fn(() => true);
  Object.assign(ctx, { isContextLost: lost });
  renderer.tick();
  expect(draw).not.toHaveBeenCalled();
  expect(ctx.clearRect).not.toHaveBeenCalled();
  lost.mockReturnValue(false);
  renderer.tick();
  expect(draw).toHaveBeenCalledOnce();
});

it("restores the live viewport before PNG encoding and after a failed capture", () => {
  vi.stubGlobal("devicePixelRatio", 2);
  const { live, ctx, canvas, camera, renderer, draw } = fixture();
  const offscreen = drawingContext();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(offscreen as never);
  renderer.resizeWindow(1368, 872);
  const originalCenter = camera.location;
  const temporary = renderer.captureCanvas(250, 200, Vector.getZero(), 0.5);
  expect(temporary.width).toBe(500);
  expect(offscreen.fillRect).toHaveBeenCalledWith(0, 0, 250, 200);
  expect(canvas.element).toBe(live);
  expect(canvas.ctx).toBe(ctx);
  expect(camera.location).toBe(originalCenter);
  expect(renderer.frameIndex).toBe(0);

  draw.mockImplementationOnce(() => {
    throw new Error("capture failed");
  });
  expect(() => renderer.captureCanvas(250, 200, Vector.getZero(), 0.5)).toThrow("capture failed");
  expect(canvas.element).toBe(live);
  expect([renderer.w, renderer.h, camera.currentScale]).toEqual([1368, 872, 0.16]);
  renderer.resizeWindow(1500, 910);
  renderer.tick();
  expect([live.width, live.height]).toEqual([3000, 1820]);
  expect(ctx.fillRect).toHaveBeenLastCalledWith(0, 0, 1500, 910);
});
