import { readFileSync } from "node:fs";
import { describe, expect, it, vi } from "vitest";
import type { Project } from "@/core/Project";

vi.mock("./RecentFileManager", () => ({ RecentFileManager: {} }));
vi.mock("../GlobalMenu", () => ({ onOpenFile: vi.fn() }));
vi.mock("@tauri-apps/plugin-fs", () => ({ exists: vi.fn() }));
vi.mock("sonner", () => ({ toast: {} }));

import {
  createCurrentFileDeepLink,
  createCurrentViewDeepLink,
  createSelectedEntityDeepLink,
  isProjectGraphDeepLink,
  parseProjectGraphUrl,
} from "./DeepLinkHandler";

describe("LaTeX desktop deep links", () => {
  const path = "D:/笔记/100%20 & 加号+.prg";
  const project = {
    uri: { fsPath: path },
    camera: { location: { x: -1.25, y: 3 }, currentScale: 2.5 },
    stageManager: { getSelectedEntities: () => [{ uuid: "formula-node" }] },
  } as unknown as Project;

  it("round-trips links for a project, a view and a selected node", () => {
    for (const [link, expected] of [
      [createCurrentFileDeepLink(project), { path }],
      [createCurrentViewDeepLink(project), { path, location: { x: -1.25, y: 3 }, zoom: 2.5 }],
      [createSelectedEntityDeepLink(project), { path, target: "formula-node" }],
    ] as const) {
      expect(link).toMatch(/^prg-latex:\/\/open\?/);
      expect(parseProjectGraphUrl(link!)).toEqual(expected);
    }
  });

  it.each(["tauri.conf.json", "tauri.latex-release.conf.json"])("keeps the official scheme outside %s", (file) => {
    const config = JSON.parse(readFileSync(new URL("../../../../src-tauri/" + file, import.meta.url), "utf8"));
    const schemes: string[] = config.plugins["deep-link"].desktop.schemes;
    expect(schemes).toEqual(["prg-latex"]);
    expect(isProjectGraphDeepLink(schemes[0] + "://open")).toBe(true);
    expect(parseProjectGraphUrl("prg://open?path=test.prg")).toBeNull();
  });
});
