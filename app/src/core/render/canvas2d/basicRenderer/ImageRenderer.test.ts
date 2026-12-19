// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { Vector } from "@graphif/data-structures";
import type { Project } from "@/core/Project";
vi.mock("@/core/Project", () => ({ Project: class {}, service: () => (value: unknown) => value }));
import { ImageRenderer } from "./ImageRenderer";

it.each([0.25, 1, 2, 4])("keeps rounded image clipping and restores it after a draw failure at zoom %s", (zoom) => {
  const ctx = {
    save: vi.fn(),
    beginPath: vi.fn(),
    moveTo: vi.fn(),
    lineTo: vi.fn(),
    closePath: vi.fn(),
    clip: vi.fn(),
    restore: vi.fn(),
    drawImage: vi.fn(),
  };
  const renderer = new ImageRenderer({
    canvas: { ctx },
    camera: { currentScale: zoom },
    renderer: {},
  } as unknown as Project);
  const image = { width: 100, height: 50 } as ImageBitmap;
  renderer.renderImageBitmap(image, new Vector(10, 20), 3, 16);
  expect(ctx.moveTo).toHaveBeenCalledWith(10 + 300 * zoom, 20 + 150 * zoom - 16);
  expect(ctx.lineTo).toHaveBeenCalledWith(10 + 300 * zoom - 16, 20 + 150 * zoom);
  expect(ctx.closePath).toHaveBeenCalledOnce();
  expect(ctx.clip).toHaveBeenCalledOnce();
  expect(ctx.restore).toHaveBeenCalledOnce();
  ctx.drawImage.mockImplementationOnce(() => {
    throw new Error("decode failure");
  });
  expect(() => renderer.renderImageElement(image, new Vector(10, 20), 3, 16)).toThrow("decode failure");
  expect(ctx.restore).toHaveBeenCalledTimes(2);
  renderer.renderImageElement(image, new Vector(10, 20), 1);
  expect(ctx.clip).toHaveBeenCalledTimes(2);
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("uses a small overview bitmap with original geometry and preserves SVG and export sources", async () => {
  class Bitmap {
    width = 2000;
    height = 1000;
    close = vi.fn();
  }
  vi.stubGlobal("ImageBitmap", Bitmap);
  const original = new Bitmap();
  const preview = Object.assign(new Bitmap(), { width: 512, height: 256 });
  vi.stubGlobal("createImageBitmap", vi.fn().mockResolvedValue(preview));
  const drawImage = vi.fn();
  const camera = { currentScale: 0.1 };
  const renderer = { requestRedraw: vi.fn(), latexForExport: undefined as unknown };
  const service = new ImageRenderer({ camera, renderer, canvas: { ctx: { drawImage } } } as unknown as Project);
  service.renderImageElement(original as ImageBitmap, Vector.getZero(), 1);
  await Promise.resolve();
  service.renderImageElement(original as ImageBitmap, Vector.getZero(), 1);
  expect(drawImage).toHaveBeenLastCalledWith(preview, 0, 0, 200, 100);
  camera.currentScale = 1;
  service.renderImageElement(original as ImageBitmap, Vector.getZero(), 1);
  expect(drawImage).toHaveBeenLastCalledWith(original, 0, 0, 2000, 1000);
  camera.currentScale = 0.1;
  renderer.latexForExport = new Map();
  service.renderImageElement(original as ImageBitmap, Vector.getZero(), 1);
  expect(drawImage).toHaveBeenLastCalledWith(original, 0, 0, 200, 100);
  const svg = Object.assign(new Image(), { width: 2000, height: 1000, src: "data:image/svg+xml,<svg/>" });
  renderer.latexForExport = undefined;
  service.renderImageElement(svg, Vector.getZero(), 1);
  expect(drawImage).toHaveBeenLastCalledWith(svg, 0, 0, 200, 100);
  service.dispose();
  expect(preview.close).toHaveBeenCalledOnce();
  expect(original.close).not.toHaveBeenCalled();
});
