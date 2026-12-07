// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/core/Project";

vi.mock("@/core/Project", () => ({ Project: class {}, service: () => (value: unknown) => value }));
vi.mock("@/core/service/Settings", () => ({ Settings: { antialiasing: "high" } }));
vi.mock("@/state", () => ({ activeTabAtom: {}, store: { get: vi.fn() } }));

import { store } from "@/state";
import { Canvas } from "./Canvas";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("Canvas lifecycle", () => {
  it("wakes the renderer when a lost drawing context is restored", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as CanvasRenderingContext2D);
    const requestRedraw = vi.fn();
    const project = { renderer: { requestRedraw }, loop: vi.fn() };
    const canvas = new Canvas(project as unknown as Project);
    canvas.element.dispatchEvent(new Event("contextrestored"));
    expect(requestRedraw).toHaveBeenCalledOnce();
    expect(project.loop).toHaveBeenCalledOnce();
    canvas.dispose();
    canvas.element.dispatchEvent(new Event("contextrestored"));
    expect(requestRedraw).toHaveBeenCalledOnce();
  });

  it("stops handling global and canvas events after repeated project closures", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as CanvasRenderingContext2D);
    const closedProjects = Array.from({ length: 20 }, () => {
      const project = {
        isRunning: true,
        loop: vi.fn(),
        controller: { pressingKeySet: new Set(["control"]) },
      };
      const canvas = new Canvas(project as unknown as Project);
      const keydown = vi.fn();
      canvas.element.addEventListener("keydown", keydown);
      canvas.dispose();
      return { project, canvas, keydown };
    });

    for (const { project, canvas, keydown } of closedProjects) {
      vi.mocked(store.get).mockReturnValue(project as never);
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
      canvas.element.dispatchEvent(new MouseEvent("mousemove"));
      expect(keydown).not.toHaveBeenCalled();
      expect(project.loop).not.toHaveBeenCalled();
    }
    vi.mocked(store.get).mockReturnValue(undefined);
    window.dispatchEvent(new KeyboardEvent("keyup", { key: "a" }));
    window.dispatchEvent(new Event("blur"));
    const refresh = new KeyboardEvent("keydown", { key: "F5", cancelable: true });
    window.dispatchEvent(refresh);
    expect(refresh.defaultPrevented).toBe(false);
    for (const { project } of closedProjects) {
      expect(project.controller.pressingKeySet.has("control")).toBe(true);
    }
  });

  it("preserves input handling for an open project", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as CanvasRenderingContext2D);
    const project = {
      isRunning: true,
      loop: vi.fn(),
      controller: { pressingKeySet: new Set(["control"]) },
    };
    const canvas = new Canvas(project as unknown as Project);
    try {
      vi.mocked(store.get).mockReturnValue(project as never);
      const keydown = vi.fn();
      canvas.element.addEventListener("keydown", keydown);
      window.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
      expect(keydown).toHaveBeenCalledOnce();
      canvas.element.dispatchEvent(new MouseEvent("mousemove"));
      expect(project.loop).toHaveBeenCalledOnce();
      window.dispatchEvent(new Event("blur"));
      expect(project.controller.pressingKeySet.size).toBe(0);
    } finally {
      canvas.dispose();
    }
  });
});
