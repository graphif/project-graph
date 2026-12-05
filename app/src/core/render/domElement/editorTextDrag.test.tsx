// @vitest-environment jsdom

import type { Project } from "@/core/Project";
import { TabWorkspace } from "@/core/TabWorkspace";
import { TextNode } from "@/core/stage/stageObject/entity/TextNode";
import LatexEditWindow from "@/sub/LatexEditWindow";
import { Vector } from "@graphif/data-structures";
import { act, isValidElement } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { InputElement } from "./inputElement";

vi.mock("@/core/Project", () => ({ Project: class {}, service: () => (value: unknown) => value }));
vi.mock("@/core/service/Settings", () => ({ Settings: { use: () => ["", vi.fn()] } }));
vi.mock("@/core/service/controlService/MouseLocation", () => ({
  MouseLocation: { clientVector: () => ({ x: 0, y: 0 }) },
}));
vi.mock("@/core/service/controlService/controller/concrete/utilsControlTools", () => ({
  autoChangeTextNodeToReferenceBlock: vi.fn(),
}));
vi.mock("@/core/service/controlService/shortcutKeysEngine/KeyBindsUI", () => ({ KeyBindsUI: {} }));
vi.mock("@/core/service/feedbackService/effectEngine/concrete/EntityShakeEffect", () => ({ EntityShakeEffect: {} }));
vi.mock("@/core/service/feedbackService/effectEngine/concrete/RectangleLittleNoteEffect", () => ({
  RectangleLittleNoteEffect: {},
}));
vi.mock("@/core/stage/stageObject/entity/LatexNode", () => ({ LatexNode: class {} }));
vi.mock("@/core/stage/stageObject/entity/TextNode", () => ({ TextNode: class {} }));
vi.mock("@/core/subWindowOpen", () => ({ createSubWindow: () => ({ id: "latex-editor" }) }));
vi.mock("@/core/TabWorkspace", () => ({ TabWorkspace: { update: vi.fn() } }));
vi.mock("@/utils/font", () => ({ resolveFontFamily: () => "sans-serif" }));
vi.mock("@/utils/latexRendering", () => ({ renderLatexPreview: async () => document.createElement("span") }));
vi.mock("i18next", () => ({ default: { t: (key: string) => key } }));
vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));

const dispatch = (target: Element, type: string) =>
  target.dispatchEvent(new Event(type, { bubbles: true, cancelable: true }));

it.each(["input", "textarea"] as const)(
  "blocks selection drags from the inline %s without canceling paste or drop",
  (tag) => {
    vi.useFakeTimers();
    const service = new InputElement({} as Project);
    try {
      if (tag === "input") void service.input(Vector.getZero(), "selected text");
      else void service.textarea("selected text");
      const editor = document.querySelector(tag)!;
      editor.select();
      expect(editor.selectionEnd).toBe(editor.value.length);
      expect(dispatch(editor, "dragstart")).toBe(false);
      expect(editor.value).toBe("selected text");
      expect(dispatch(editor, "paste")).toBe(true);
      expect(dispatch(editor, "drop")).toBe(true);
    } finally {
      vi.clearAllTimers();
      vi.useRealTimers();
      document.body.replaceChildren();
    }
  },
);

it("blocks drags from the LaTeX source, preview and preamble while leaving the board alone", async () => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  const container = document.createElement("div");
  const canvas = document.createElement("canvas");
  document.body.append(container, canvas);
  const root = createRoot(container);
  try {
    LatexEditWindow.open(
      {} as Project,
      Object.assign(Object.create(TextNode.prototype), { text: "selected text" }),
      true,
    );
    const editorContent = vi.mocked(TabWorkspace.update).mock.lastCall?.[1].children;
    if (!isValidElement(editorContent)) throw new Error("Expected the LaTeX editor in the subwindow");
    await act(async () => root.render(editorContent));
    const source = container.querySelector("textarea")!;
    expect(source.selectionEnd).toBe(source.value.length);
    expect(dispatch(source, "dragstart")).toBe(false);
    expect(dispatch(container.querySelector('[aria-label="latexEditor.preview"]')!, "dragstart")).toBe(false);
    expect(dispatch(source, "paste")).toBe(true);
    expect(dispatch(canvas, "drop")).toBe(true);
    expect(dispatch(canvas, "dragstart")).toBe(true);

    await act(async () => container.querySelector<HTMLButtonElement>('button[type="button"]')!.click());
    const preamble = container.querySelector("textarea")!;
    expect(preamble.placeholder).toContain("usepackage");
    expect(dispatch(preamble, "dragstart")).toBe(false);
  } finally {
    await act(async () => root.unmount());
    container.remove();
    canvas.remove();
    vi.unstubAllGlobals();
  }
});
