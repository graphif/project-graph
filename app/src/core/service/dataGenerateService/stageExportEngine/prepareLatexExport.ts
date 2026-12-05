import type { Project } from "@/core/Project";
import type { Entity } from "@/core/stage/stageObject/abstract/StageEntity";
import { LatexNode } from "@/core/stage/stageObject/entity/LatexNode";
import { TextNode } from "@/core/stage/stageObject/entity/TextNode";
import i18next from "i18next";
import { toast } from "sonner";

export type LatexExportImage = { image: HTMLImageElement; scale: number };
export type PreparedLatex = Map<TextNode | LatexNode, LatexExportImage>;

export async function prepareLatexExport(
  project: Project,
  entities: Entity[],
  signal?: AbortSignal,
): Promise<PreparedLatex> {
  const result: PreparedLatex = new Map();
  const timeout = AbortSignal.timeout(120_000);
  const controller = new AbortController();
  const waitSignal = AbortSignal.any(signal ? [signal, timeout, controller.signal] : [timeout, controller.signal]);
  let notice: ReturnType<typeof toast.loading> | undefined;
  const timer = window.setTimeout(() => {
    notice = toast.loading(i18next.t("latexEditor.exportWaiting", { ns: "common" }));
  }, 500);
  try {
    waitSignal.throwIfAborted();
    await Promise.all(
      entities.map(async (entity) => {
        if (entity.isHiddenBySectionCollapse || project.sectionMethods.isEntityHiddenByBigTitleSection(entity)) return;
        if (entity instanceof TextNode) {
          const latex = await project.textNodeRenderer.prepareLatexImage(entity, waitSignal);
          if (latex) result.set(entity, latex);
        } else if (entity instanceof LatexNode) {
          result.set(entity, await entity.prepareLatexImage(waitSignal));
        }
      }),
    );
    waitSignal.throwIfAborted();
    return result;
  } catch (error) {
    if (!timeout.aborted || signal?.aborted) throw error;
    throw new Error(i18next.t("latexEditor.exportTimeout", { ns: "common" }), { cause: error });
  } finally {
    controller.abort();
    window.clearTimeout(timer);
    if (notice !== undefined) toast.dismiss(notice);
  }
}
