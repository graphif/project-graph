// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Color } from "@graphif/data-structures";

vi.mock("@/core/Project", () => ({ Project: class Project {} }));
vi.mock("@/core/stage/stageObject/abstract/ConnectableEntity", () => ({
  ConnectableEntity: class ConnectableEntity {
    details = [];
    parentSection = null;
    updateFatherSectionByMove() {}
  },
}));
vi.mock("sonner", () => ({ toast: { error: vi.fn() } }));

import { LatexNode } from "./LatexNode";

describe("LatexNode rendering and measurement", () => {
  const originalImage = globalThis.Image;
  const originalCreateObjectURL = URL.createObjectURL;
  const originalRevokeObjectURL = URL.revokeObjectURL;
  const originalRaf = globalThis.requestAnimationFrame;

  beforeEach(() => {
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    Object.defineProperty(document, "fonts", {
      configurable: true,
      value: { ready: Promise.resolve() },
    });
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
      cb(0);
      return 1;
    });
    URL.createObjectURL = vi.fn(() => "blob:mock-latex-svg");
    URL.revokeObjectURL = vi.fn();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.stubGlobal("Image", originalImage);
    vi.stubGlobal("requestAnimationFrame", originalRaf);
    URL.createObjectURL = originalCreateObjectURL;
    URL.revokeObjectURL = originalRevokeObjectURL;
  });

  function createProject() {
    return {
      stageStyleManager: {
        currentStyle: {
          StageObjectBorder: new Color(255, 255, 255, 1),
        },
      },
    };
  }

  function stubMockImage(options: { naturalWidth: number; naturalHeight: number }) {
    let serializedSvg = "";
    const createObjectURLMock = vi.fn((blob: Blob) => {
      void blob.text().then((text) => {
        serializedSvg = text;
      });
      return "blob:mock-latex-svg";
    });
    URL.createObjectURL = createObjectURLMock;

    class MockImage {
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      naturalWidth = options.naturalWidth;
      naturalHeight = options.naturalHeight;
      width = options.naturalWidth;
      height = options.naturalHeight;

      set src(_value: string) {
        queueMicrotask(() => {
          this.onload?.();
        });
      }
    }

    vi.stubGlobal("Image", MockImage);
    return {
      getSvgBlob: () => createObjectURLMock.mock.calls.at(-1)?.[0] as Blob | undefined,
      getSerializedSvg: () => serializedSvg,
    };
  }

  it("isolates measurement inside a shadow root, registers embedded fonts once, and cleans up DOM nodes", async () => {
    let measuredInsideShadowRoot = false;
    const appendSpy = vi.spyOn(document.body, "appendChild");
    appendSpy.mockImplementation(((node: Node) => {
      const appended = HTMLElement.prototype.appendChild.call(document.body, node);
      if (node instanceof HTMLElement && node.shadowRoot) {
        const inner = node.shadowRoot.querySelector("div");
        if (inner) {
          measuredInsideShadowRoot = true;
          vi.spyOn(inner, "getBoundingClientRect").mockReturnValue({
            width: 196.4,
            height: 155.2,
            top: 0,
            left: 0,
            right: 196.4,
            bottom: 155.2,
            x: 0,
            y: 0,
            toJSON: () => ({}),
          });
        }
      }
      return appended;
    }) as typeof document.body.appendChild);

    const { getSvgBlob } = stubMockImage({ naturalWidth: 197, naturalHeight: 156 });
    const node = new LatexNode(createProject() as never, {
      latexSource: String.raw`\frac{|PF|}{d(P,l)}=e`,
    });

    await vi.waitFor(() => expect(node.state).toBe("success"));

    expect(measuredInsideShadowRoot).toBe(true);
    expect(document.head.querySelectorAll("style[data-katex-embedded-fonts]")).toHaveLength(1);
    expect(document.body.children).toHaveLength(0);

    const svgText = await getSvgBlob()!.text();
    expect(svgText).toContain('width="197"');
    expect(svgText).toContain('height="156"');
    expect(svgText).toContain('viewBox="0 0 197 156"');

    // Re-rendering should not duplicate the @font-face style tag
    await node.updateLatex(String.raw`\frac{|PF|}{d(P,l)}=e`);
    expect(document.head.querySelectorAll("style[data-katex-embedded-fonts]")).toHaveLength(1);
    expect(document.body.children).toHaveLength(0);
  });

  it("calibrates collisionBox and svgOriginalSize against loaded image natural dimensions and scale", async () => {
    const appendSpy = vi.spyOn(document.body, "appendChild");
    appendSpy.mockImplementation(((node: Node) => {
      const appended = HTMLElement.prototype.appendChild.call(document.body, node);
      const target = node instanceof HTMLElement ? (node.shadowRoot?.querySelector("div") ?? node) : null;
      if (target instanceof HTMLElement) {
        vi.spyOn(target, "getBoundingClientRect").mockReturnValue({
          width: 182,
          height: 155,
          top: 0,
          left: 0,
          right: 182,
          bottom: 155,
          x: 0,
          y: 0,
          toJSON: () => ({}),
        });
      }
      return appended;
    }) as typeof document.body.appendChild);

    stubMockImage({ naturalWidth: 209, naturalHeight: 156 });
    const node = new LatexNode(createProject() as never, {
      latexSource: String.raw`\frac{|PF|}{d(P,l)}=e`,
      fontScaleLevel: 2,
    });

    await vi.waitFor(() => expect(node.state).toBe("success"));

    expect(node.svgOriginalSize.x).toBe(209);
    expect(node.svgOriginalSize.y).toBe(156);
    expect(node.collisionBox.getRectangle().size.x).toBe(209 * node.getScale());
    expect(node.collisionBox.getRectangle().size.y).toBe(156 * node.getScale());
  });

  it("uses the widest extent across container rect, scrollWidth, and .katex box plus padding", async () => {
    const appendSpy = vi.spyOn(document.body, "appendChild");
    appendSpy.mockImplementation(((node: Node) => {
      const appended = HTMLElement.prototype.appendChild.call(document.body, node);
      const inner = node instanceof HTMLElement ? node.shadowRoot?.querySelector("div") : null;
      if (inner instanceof HTMLElement) {
        vi.spyOn(inner, "getBoundingClientRect").mockReturnValue({
          width: 180,
          height: 150,
          top: 0,
          left: 0,
          right: 180,
          bottom: 150,
          x: 0,
          y: 0,
          toJSON: () => ({}),
        });
        const katexEl = inner.querySelector<HTMLElement>(".katex");
        if (katexEl) {
          vi.spyOn(katexEl, "getBoundingClientRect").mockReturnValue({
            width: 201.3,
            height: 155.1,
            top: 0,
            left: 0,
            right: 201.3,
            bottom: 155.1,
            x: 0,
            y: 0,
            toJSON: () => ({}),
          });
        }
      }
      return appended;
    }) as typeof document.body.appendChild);

    const { getSvgBlob } = stubMockImage({ naturalWidth: 0, naturalHeight: 0 });
    const node = new LatexNode(createProject() as never, {
      latexSource: String.raw`\frac{|PF|}{d(P,l)}=e`,
    });

    await vi.waitFor(() => expect(node.state).toBe("success"));

    // 201.3 + 4 * 2 = 209.3 -> ceil = 210; 155.1 -> ceil = 156
    const svgText = await getSvgBlob()!.text();
    expect(svgText).toContain('width="210"');
    expect(svgText).toContain('height="156"');
    expect(svgText).toContain('viewBox="0 0 210 156"');
    expect(node.collisionBox.getRectangle().size.x).toBe(210);
    expect(node.collisionBox.getRectangle().size.y).toBe(156);
  });
});
