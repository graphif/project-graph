// @vitest-environment jsdom

import { afterEach, describe, expect, it, vi } from "vitest";
import type { Project } from "@/core/Project";

vi.mock("@/core/Project", () => ({ Project: class {}, service: () => (value: unknown) => value }));
vi.mock("@/core/service/Settings", () => ({
  Settings: { antialiasing: "high", windowBackgroundAlpha: 1, isStealthModeEnabled: false, watch: vi.fn() },
}));
vi.mock("@/state", () => ({ activeTabAtom: {}, store: { get: vi.fn() } }));

import { store } from "@/state";
import { Settings } from "@/core/service/Settings";
import { Canvas } from "./Canvas";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("Canvas lifecycle", () => {
  it("keeps an opaque backdrop through a canvas reset and removes it for transparency, stealth and unmount", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as CanvasRenderingContext2D);
    vi.stubGlobal(
      "ResizeObserver",
      class {
        observe() {}
        disconnect() {}
      },
    );
    const unwatch = vi.fn();
    const listeners = new Map<string, () => void>();
    vi.mocked(Settings.watch).mockImplementation((key, callback) => {
      const notify = () => callback(Settings[key]);
      listeners.set(key, notify);
      notify();
      return unwatch;
    });
    const scene = { renderer: { resizeWindow: vi.fn() } };
    const canvas = new Canvas(scene as unknown as Project);
    const wrapper = document.createElement("div");
    const opaque = () => wrapper.hasAttribute("data-pg-opaque-canvas");
    try {
      canvas.mount(wrapper);
      canvas.element.width = 1;
      expect(opaque()).toBe(true);

      Settings.windowBackgroundAlpha = 0.72;
      listeners.get("windowBackgroundAlpha")?.();
      expect(opaque()).toBe(false);

      Settings.windowBackgroundAlpha = 1;
      Settings.isStealthModeEnabled = true;
      listeners.get("isStealthModeEnabled")?.();
      expect(opaque()).toBe(false);

      Settings.isStealthModeEnabled = false;
      listeners.get("isStealthModeEnabled")?.();
      expect(opaque()).toBe(true);
      canvas.unmount();
      expect(opaque()).toBe(false);
      expect(unwatch).toHaveBeenCalledTimes(2);
    } finally {
      Settings.windowBackgroundAlpha = 1;
      Settings.isStealthModeEnabled = false;
      canvas.dispose();
      vi.mocked(Settings.watch).mockReset();
    }
  });

  it("wakes the renderer when a lost drawing context is restored", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue({} as CanvasRenderingContext2D);
    const requestRedraw = vi.fn();
    const project = { renderer: { requestRedraw, tick: vi.fn() }, loop: vi.fn() };
    const canvas = new Canvas(project as unknown as Project);
    canvas.element.dispatchEvent(new Event("contextrestored"));
    expect(requestRedraw).toHaveBeenCalledOnce();
    expect(project.loop).toHaveBeenCalledOnce();
    expect(project.renderer.tick).toHaveBeenCalledOnce();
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
