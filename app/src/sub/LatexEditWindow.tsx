import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import type { Project } from "@/core/Project";
import { Settings } from "@/core/service/Settings";
import { MouseLocation } from "@/core/service/controlService/MouseLocation";
import { autoChangeTextNodeToReferenceBlock } from "@/core/service/controlService/controller/concrete/utilsControlTools";
import { LatexNode } from "@/core/stage/stageObject/entity/LatexNode";
import { TextNode } from "@/core/stage/stageObject/entity/TextNode";
import { createSubWindow } from "@/core/subWindowOpen";
import { TabWorkspace } from "@/core/TabWorkspace";
import { resolveFontFamily } from "@/utils/font";
import { renderLatexPreview } from "@/utils/latexRendering";
import { Vector } from "@graphif/data-structures";
import { Rectangle } from "@graphif/shapes";
import i18next from "i18next";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";

const openEditors = new WeakMap<LatexNode | TextNode, string>();

function LatexPreview({
  source,
  kind,
  preamble,
  fontFamily,
  fontWeight,
}: {
  source: string;
  kind: "text" | "formula";
  preamble: string;
  fontFamily: string;
  fontWeight?: string;
}) {
  const { t } = useTranslation("common");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const outputRef = useRef<HTMLDivElement>(null);
  const previewRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const output = outputRef.current;
    const preview = previewRef.current;
    if (!output || !preview) return;
    setError("");
    if (!source.trim()) {
      output.replaceChildren();
      setPending(false);
      return;
    }
    const request = new AbortController();
    setPending(true);
    const timeout = window.setTimeout(() => {
      const color = getComputedStyle(preview).color;
      void renderLatexPreview(
        { source, kind, preamble, fontFamily, fontWeight, fontSize: 18, color },
        request.signal,
      ).then(
        (element) => {
          if (request.signal.aborted) return;
          if (element instanceof HTMLImageElement) {
            element.alt = source;
            element.style.maxWidth = "none";
          }
          output.replaceChildren(element);
          setPending(false);
        },
        (reason: unknown) => {
          if (request.signal.aborted) return;
          setError(reason instanceof Error ? reason.message : String(reason));
          setPending(false);
        },
      );
    }, 80);
    return () => {
      request.abort();
      window.clearTimeout(timeout);
    };
  }, [source, kind, preamble, fontFamily, fontWeight]);

  return (
    <div
      ref={previewRef}
      className="bg-background text-foreground relative h-60 min-w-0 overflow-auto rounded-md border p-3"
      aria-label={t("latexEditor.preview")}
      aria-busy={pending}
    >
      {error && (
        <pre className="text-destructive text-sm whitespace-pre-wrap" role="alert">
          {error}
        </pre>
      )}
      {pending && (
        <p className="bg-background text-muted-foreground absolute right-2 bottom-2 text-xs" role="status">
          {t("latexEditor.compiling")}
        </p>
      )}
      <div ref={outputRef} />
    </div>
  );
}

function LatexEditWindowContent({
  initialLatex,
  kind,
  fontFamily,
  fontWeight,
  selectAll,
  onConfirm,
}: {
  initialLatex: string;
  kind: "text" | "formula";
  fontFamily?: string;
  fontWeight?: string;
  selectAll: boolean;
  onConfirm: (latex: string) => void;
}) {
  const { t } = useTranslation("common");
  const [latex, setLatex] = useState(initialLatex);
  const [preamble, setPreamble] = Settings.use("latexPreamble");
  const [draftPreamble, setDraftPreamble] = useState<string | null>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    input.focus();
    if (selectAll) input.select();
    else input.setSelectionRange(input.value.length, input.value.length);
  }, [selectAll]);

  const submit = () => {
    if (draftPreamble !== null) {
      setPreamble(draftPreamble);
      setDraftPreamble(null);
      return;
    }
    onConfirm(latex);
  };

  return (
    <form
      className="flex w-full min-w-0 flex-col gap-3 p-3"
      onDragStart={(event) => event.preventDefault()}
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      onKeyDown={(event) => {
        if ((event.ctrlKey || event.metaKey) && event.key === "Enter" && !event.nativeEvent.isComposing) {
          event.preventDefault();
          event.stopPropagation();
          submit();
        }
      }}
    >
      {draftPreamble === null ? (
        <>
          <div className="grid min-w-0 grid-cols-2 gap-3">
            <label className="flex min-w-0 flex-col gap-1 text-sm">
              {t("latexEditor.source")}
              <Textarea
                ref={inputRef}
                className="h-60 resize-none font-mono"
                value={latex}
                onChange={(event) => setLatex(event.target.value)}
                spellCheck={false}
              />
            </label>
            <div className="flex min-w-0 flex-col gap-1 text-sm">
              {t("latexEditor.preview")}
              <LatexPreview
                source={latex}
                kind={kind}
                preamble={preamble}
                fontFamily={resolveFontFamily(fontFamily, fontWeight)}
                fontWeight={fontWeight}
              />
            </div>
          </div>
          {kind === "text" && <p className="text-muted-foreground text-xs">{t("latexEditor.help")}</p>}
        </>
      ) : (
        <label className="flex min-w-0 flex-col gap-2 text-sm">
          {t("latexEditor.preamble")}
          <Textarea
            className="h-60 resize-none font-mono"
            placeholder={"\\usepackage{mathtools}"}
            value={draftPreamble}
            onChange={(event) => setDraftPreamble(event.target.value)}
            spellCheck={false}
          />
          <span className="text-muted-foreground text-xs">{t("latexEditor.preambleHelp")}</span>
        </label>
      )}
      <div className="flex items-center justify-between gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => setDraftPreamble(draftPreamble === null ? preamble : null)}
        >
          {t(draftPreamble === null ? "latexEditor.preamble" : "latexEditor.cancel")}
        </Button>
        <div className="flex items-center gap-2">
          <span className="text-muted-foreground text-xs">Ctrl/⌘ + Enter</span>
          <Button type="submit" size="sm">
            {t("latexEditor.save")}
          </Button>
        </div>
      </div>
    </form>
  );
}

LatexEditWindowContent.open = (project: Project, node: LatexNode | TextNode, selectAll = false) => {
  const openId = openEditors.get(node);
  const openTab = openId ? TabWorkspace.get(openId) : undefined;
  if (openTab && !openTab.closing) {
    TabWorkspace.focus(openTab.id);
    return;
  }
  const width = Math.min(800, window.innerWidth - 24);
  const height = Math.min(400, window.innerHeight - 24);
  const mouse = MouseLocation.clientVector();
  const location = new Vector(
    Math.max(8, Math.min(mouse.x, window.innerWidth - width - 12)),
    Math.max(8, Math.min(mouse.y, window.innerHeight - height - 12)),
  );
  const isText = node instanceof TextNode;
  const win = createSubWindow("LatexEditWindow", {
    title: i18next.t(isText ? "latexEditor.textTitle" : "latexEditor.formulaTitle", { ns: "common" }),
    rect: new Rectangle(location, new Vector(width, height)),
    closeWhenClickOutside: false,
    closable: true,
    children: null,
  });
  openEditors.set(node, win.id);
  const initialLatex = isText ? node.text : node.latexSource;
  TabWorkspace.update(win.id, {
    children: (
      <LatexEditWindowContent
        initialLatex={initialLatex}
        kind={isText ? "text" : "formula"}
        fontFamily={isText ? node.fontFamily : undefined}
        fontWeight={isText ? node.fontWeight : undefined}
        selectAll={selectAll}
        onConfirm={async (source) => {
          if (isText) project.textNodeRenderer.retryLatex(node);
          if (source !== initialLatex) {
            if (isText) node.rename(source);
            else void node.updateLatex(source);
            project.historyManager.recordStep();
            project.controller.resetCountdownTimer();
          }
          await TabWorkspace.close(win.id);
          if (isText && source !== initialLatex) await autoChangeTextNodeToReferenceBlock(project, node);
        }}
      />
    ),
  });
};

export default LatexEditWindowContent;
