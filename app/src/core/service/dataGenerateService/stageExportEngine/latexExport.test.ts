// @vitest-environment jsdom

import { Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import { afterEach, expect, it, vi } from "vitest";
import type { Project } from "@/core/Project";

vi.mock("@/core/Project", () => ({ Project: class {} }));
vi.mock("@/core/loadAllServices", () => ({ loadAllServicesBeforeInit: vi.fn() }));
vi.mock("@/core/service/dataFileService/RecentFileManager", () => ({ RecentFileManager: {} }));
vi.mock("@/core/service/dataFileService/ReferenceFileScanner", () => ({ ReferenceFileScanner: {} }));
vi.mock("@/core/stage/stageObject/entity/Section", () => ({ Section: class {} }));
vi.mock("@/core/stage/stageObject/entity/TextNode", () => ({ TextNode: class {} }));
vi.mock("@/core/stage/stageObject/entity/LatexNode", () => ({ LatexNode: class {} }));
vi.mock("sonner", () => ({ toast: { loading: vi.fn(), dismiss: vi.fn() } }));

import { TextNode } from "@/core/stage/stageObject/entity/TextNode";
import { GenerateScreenshot } from "../generateScreenshot";

function screenshotProject(prepareLatexImage: () => Promise<{ image: HTMLImageElement; scale: number }>) {
  const node = Object.create(TextNode.prototype) as TextNode;
  const canvas = document.createElement("canvas");
  const renderExportFrame = vi.fn();
  const project = {
    camera: { currentScale: 1, targetScale: 1, location: Vector.getZero() },
    stageManager: { getEntities: () => [node] },
    sectionMethods: { isEntityHiddenByBigTitleSection: () => false },
    textNodeRenderer: { prepareLatexImage },
    canvas: { element: canvas, ctx: canvas.getContext("2d") },
    renderer: { isOverView: () => false, renderExportFrame, requestRedraw: vi.fn(), w: 100, h: 100 },
  } as unknown as Project;
  return { node, project, renderExportFrame };
}

afterEach(() => vi.restoreAllMocks());

it("waits for the actual formula image before drawing or taking a PNG", async () => {
  let finish!: (image: { image: HTMLImageElement; scale: number }) => void;
  const formula = new Promise<{ image: HTMLImageElement; scale: number }>((resolve) => {
    finish = resolve;
  });
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({ scale: vi.fn() } as never);
  const snapshot = vi.spyOn(HTMLCanvasElement.prototype, "toBlob").mockImplementation((callback) => {
    callback(new Blob(["png"], { type: "image/png" }));
  });
  const { node, project, renderExportFrame } = screenshotProject(() => formula);
  const pending = GenerateScreenshot.generateFromActiveProject(
    project,
    new Rectangle(Vector.getZero(), new Vector(100, 100)),
  );
  await Promise.resolve();
  expect(renderExportFrame).not.toHaveBeenCalled();
  expect(snapshot).not.toHaveBeenCalled();
  const latex = { image: new Image(), scale: 1 };
  finish(latex);
  expect(await pending).toHaveProperty("type", "image/png");
  expect(renderExportFrame).toHaveBeenCalledWith(new Map([[node, latex]]));
  expect(snapshot).toHaveBeenCalledOnce();
});

it("propagates a formula failure before drawing the PNG", async () => {
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({ scale: vi.fn() } as never);
  const { project, renderExportFrame } = screenshotProject(() => Promise.reject(new Error("macros unavailable")));
  await expect(
    GenerateScreenshot.generateFromActiveProject(project, new Rectangle(Vector.getZero(), new Vector(100, 100))),
  ).rejects.toThrow("macros unavailable");
  expect(renderExportFrame).not.toHaveBeenCalled();
});
