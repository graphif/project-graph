import { katexEmbeddedCss } from "@/utils/katexEmbeddedCss";
import { extractLatexSource } from "@/utils/latex";
import katex from "katex";
import "katex/dist/katex.min.css";

export type LatexRenderOptions = {
  source: string;
  kind: "formula" | "text";
  preamble: string;
  fontFamily: string;
  fontWeight?: string;
  fontSize: number;
  color: string;
  width?: number;
};

type LatexPart = { source: string; kind: "plain" | "inline" | "display" };

const mathEnvironments =
  /^(?:equation|align|alignat|aligned|alignedat|gather|gathered|multline|flalign|split|cases|array|[pbBvV]?matrix|smallmatrix)\*?$/;
const standaloneEnvironments = /^(?:equation|align|alignat|gather|multline|flalign)\*?$/;
const textCommand = /(?<!\\)\\(?:[a-zA-Z]+\*?\s*\{|(?:item|par|noindent|smallskip|medskip|bigskip)\b)/;

function splitLatex(source: string): LatexPart[] {
  const parts: LatexPart[] = [];
  const opening = /\\begin\{([A-Za-z*]+)\}|\\\(|\\\[|\$\$|\$/g;
  let position = 0;
  let match: RegExpExecArray | null;
  while ((match = opening.exec(source)) !== null) {
    if (isEscaped(source, match.index)) continue;
    const [token, environment] = match;
    if (environment && !mathEnvironments.test(environment)) continue;
    const closing = environment ? `\\end{${environment}}` : token === "\\(" ? "\\)" : token === "\\[" ? "\\]" : token;
    let end = source.indexOf(closing, opening.lastIndex);
    while (end !== -1 && isEscaped(source, end)) end = source.indexOf(closing, end + closing.length);
    if (end === -1 || end === opening.lastIndex) continue;

    if (position < match.index) parts.push({ kind: "plain", source: source.slice(position, match.index) });
    position = end + closing.length;
    parts.push({
      kind: token === "$" || token === "\\(" ? "inline" : "display",
      source: environment ? source.slice(match.index, position) : source.slice(opening.lastIndex, end),
    });
    opening.lastIndex = position;
  }
  if (position < source.length) parts.push({ kind: "plain", source: source.slice(position) });
  return parts;
}

function isEscaped(source: string, position: number): boolean {
  let start = position;
  while (source[start - 1] === "\\") start--;
  return (position - start) % 2 !== 0;
}

export function hasLatexContent(source: string): boolean {
  return /[$\\]/.test(source) && (splitLatex(source).some((part) => part.kind !== "plain") || textCommand.test(source));
}

function displaySource(source: string): string {
  const environment = /^\\begin\{([^}]+)\}/.exec(source.trim())?.[1];
  if (environment && standaloneEnvironments.test(environment)) return source;
  return `\\[${source}\n\\]`;
}

function escapeProse(source: string): string {
  return source
    .replace(/\\\$|[\\{}$%#&_~^]/g, (character) => {
      if (character === "\\$") return "\\$";
      if (character === "\\") return "\\textbackslash{}";
      if (character === "~") return "\\textasciitilde{}";
      if (character === "^") return "\\textasciicircum{}";
      return `\\${character}`;
    })
    .replace(/\r?\n/g, "\\par\n");
}

function preserveProseBreaks(source: string): string {
  if (source.includes("\\begin{")) return source;
  let braceDepth = 0;
  const lines = source.split(/\r?\n/);
  return lines
    .map((line, index) => {
      const commands = line.replace(/\\[{}%\\]/g, "").split("%")[0];
      for (const character of commands) {
        if (character === "{") braceDepth++;
        if (character === "}") braceDepth--;
      }
      if (index === lines.length - 1) return line;
      return line + (braceDepth === 0 ? "\n\\par\n" : "\n");
    })
    .join("");
}

export function buildLatexDocument(options: LatexRenderOptions): string {
  const { source, kind, preamble } = options;
  const parts = splitLatex(source);
  const isDocument = /^\s*\\documentclass(?:\[|\{)/.test(source);
  if (kind === "text" && isDocument) {
    const bodyStart = source.indexOf("\\begin{document}");
    if (bodyStart !== -1) return source.slice(0, bodyStart) + preamble + "\n" + source.slice(bodyStart);
  }

  const body =
    kind === "formula"
      ? displaySource(source)
      : parts
          .map((part) => {
            if (part.kind === "inline") return `\\(${part.source}\\)`;
            if (part.kind === "display") return `\n${displaySource(part.source)}\n`;
            return textCommand.test(part.source) ? preserveProseBreaks(part.source) : escapeProse(part.source);
          })
          .join("");
  const width = options.width === undefined ? 600 : Math.min(3500, (options.width * 10) / options.fontSize);
  const useCjk = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}]/u.test(source + preamble);
  const cjkSetup = useCjk ? "\\usepackage{xeCJK}\n\\setCJKmainfont{FandolHei-Regular.otf}" : "";
  return String.raw`\documentclass[10pt,border=1pt,varwidth=${width}pt]{standalone}
\usepackage{amsmath,amssymb}
${cjkSetup}
${preamble}
\begin{document}
\setlength{\parindent}{0pt}
${body}
\end{document}
`;
}

type BrowserRenderer = (source: string, display: boolean) => string;

let snapshotQueue: Promise<unknown> = Promise.resolve();

export function renderLatexPreview(options: LatexRenderOptions, signal?: AbortSignal) {
  return renderLatex(options, (resolved, render) => createBrowserContent(resolved, render), signal);
}

export function renderLatexImage(options: LatexRenderOptions, signal?: AbortSignal) {
  return renderLatex(
    options,
    (resolved, render, useKatexCss) => {
      const snapshot = snapshotQueue.then(async () => {
        signal?.throwIfAborted();
        await new Promise<void>((resolve) => {
          if (typeof window.requestIdleCallback === "function") {
            window.requestIdleCallback(() => resolve(), { timeout: 100 });
          } else {
            window.setTimeout(resolve, 16);
          }
        });
        signal?.throwIfAborted();
        return snapshotBrowserContent(createBrowserContent(resolved, render), useKatexCss);
      });
      snapshotQueue = snapshot.catch(() => undefined);
      return snapshot;
    },
    signal,
  );
}

async function renderLatex<T extends HTMLElement>(
  options: LatexRenderOptions,
  display: (resolved: LatexRenderOptions, render: BrowserRenderer, useKatexCss: boolean) => T | Promise<T>,
  signal?: AbortSignal,
): Promise<HTMLImageElement | T> {
  if (options.kind === "formula") {
    const formula = extractLatexSource(options.source);
    if (formula !== null) options = { ...options, source: formula };
  }
  const textOnly = options.kind === "text" && !hasLatexContent(options.source);
  const preamble = parsePreamble(textOnly ? "" : options.preamble);
  if (preamble) {
    if (preamble.katexCompatible) {
      try {
        return await display(
          options,
          (source, displayMode) =>
            katex.renderToString(preamble.macros ? `${preamble.macros}\n${source}` : source, {
              displayMode,
              throwOnError: true,
              output: "html",
            }),
          true,
        );
      } catch (error) {
        if (!(error instanceof katex.ParseError || error instanceof SyntaxError)) throw error;
      }
    }
    try {
      const { createMathJaxRenderer } = await import("@/utils/latexMathJax");
      signal?.throwIfAborted();
      return await display(options, createMathJaxRenderer(preamble.macros, preamble.packages), false);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      if (!/undefined control sequence|unknown environment|requires XeLaTeX/i.test(error.message)) throw error;
    }
  }
  if (signal) await new Promise((resolve) => window.setTimeout(resolve, 300));
  signal?.throwIfAborted();
  return renderWithXeLatex(options, signal);
}

function parsePreamble(preamble: string) {
  const supported = new Map([
    ["amsmath", "ams"],
    ["amssymb", "ams"],
    ["amsfonts", "ams"],
    ["mathtools", "mathtools"],
    ["physics", "physics"],
    ["mhchem", "mhchem"],
    ["braket", "braket"],
    ["cancel", "cancel"],
    ["cases", "cases"],
    ["empheq", "empheq"],
    ["gensymb", "gensymb"],
    ["upgreek", "upgreek"],
    ["amscd", "amscd"],
    ["bussproofs", "bussproofs"],
    ["centernot", "centernot"],
  ]);
  const packages = new Set<string>();
  let needsXeLatex = false;
  const macros = preamble
    .replace(/(?<!\\)%[^\n]*/g, "")
    .replace(/\\usepackage(\[[^\]]*\])?\{([^}]+)\}/g, (_, options, names: string) => {
      if (options) needsXeLatex = true;
      for (const name of names.split(",")) {
        const extension = supported.get(name.trim());
        if (extension) packages.add(extension);
        else needsXeLatex = true;
      }
      return "";
    });
  return needsXeLatex
    ? null
    : {
        macros: macros.trim(),
        packages: [...packages],
        katexCompatible: [...packages].every((name) => name === "ams" || name === "mathtools"),
      };
}

async function renderWithXeLatex(options: LatexRenderOptions, signal?: AbortSignal): Promise<HTMLImageElement> {
  const { renderLatexPdf } = await import("@/utils/latexWasm");
  return renderLatexPdf(buildLatexDocument(options), options.fontSize, options.color, signal);
}

const latexLayout = `
    .pg-latex .katex .text, .pg-latex .katex .cjk_fallback { font-family: inherit; }
    .pg-latex .katex .katex-html .tag { position: static; margin-left: 1em; }
    .pg-latex .katex-display { margin: 0.35em 0; text-align: left; }
    .pg-latex .katex-display > .katex { text-align: left; }
    .pg-latex mjx-container[display="true"] { display: block; margin: 0.35em 0; }
    .pg-latex .katex { font-size: 1em; }`;

function createBrowserContent(options: LatexRenderOptions, render: BrowserRenderer) {
  const content = document.createElement("div");
  content.className = "pg-latex";
  const style = document.createElement("style");
  style.textContent = latexLayout;
  content.appendChild(style);
  const parts =
    options.kind === "formula" ? ([{ kind: "display", source: options.source }] as const) : splitLatex(options.source);
  for (const part of parts) {
    if (part.kind === "plain") {
      if (textCommand.test(part.source)) throw new SyntaxError("LaTeX text command requires XeLaTeX");
      const text = document.createElement("span");
      text.style.fontFamily = "inherit";
      text.style.whiteSpace = options.width === undefined ? "pre" : "pre-wrap";
      text.textContent = part.source.replace(/\\\$/g, "$");
      content.appendChild(text);
    } else {
      const displayMode = part.kind === "display";
      const formula = document.createElement(displayMode ? "div" : "span");
      formula.style.fontFamily = options.fontFamily;
      formula.style.whiteSpace = "nowrap";
      if (!displayMode) formula.style.display = "inline-block";
      formula.innerHTML = render(part.source, displayMode);
      for (const text of formula.querySelectorAll<HTMLElement>(".text, .cjk_fallback")) {
        text.style.fontFamily = options.fontFamily;
      }
      for (const text of formula.querySelectorAll("svg text")) text.setAttribute("font-family", options.fontFamily);
      content.appendChild(formula);
    }
  }

  Object.assign(content.style, {
    fontFamily: options.fontFamily,
    fontWeight: options.fontWeight || "normal",
    fontSize: `${options.fontSize}px`,
    lineHeight: "1.5",
    color: options.color,
    boxSizing: "border-box",
    display: "inline-block",
    width: "max-content",
    maxWidth: options.width ? `${options.width}px` : "none",
    whiteSpace: options.width === undefined ? "nowrap" : "normal",
    overflowWrap: "anywhere",
    padding: "1px",
  });
  return content;
}

async function snapshotBrowserContent(content: HTMLDivElement, useKatexCss: boolean): Promise<HTMLImageElement> {
  const style = content.querySelector("style");
  if (style && useKatexCss) style.textContent = katexEmbeddedCss + latexLayout;
  Object.assign(content.style, { position: "fixed", left: "-99999px", top: "0", visibility: "hidden" });
  document.body.append(content);
  try {
    await document.fonts.ready;
    const layoutWidth = Math.ceil(content.getBoundingClientRect().width);
    content.style.width = `${layoutWidth}px`;
    // Keep the measured line width inside the SVG, with separate room for glyph overhang.
    const width = Math.ceil(Math.max(layoutWidth, content.scrollWidth)) + 2;
    const height = Math.ceil(Math.max(content.getBoundingClientRect().height, content.scrollHeight)) + 2;
    Object.assign(content.style, {
      position: "static",
      visibility: "visible",
    });
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("width", String(width));
    svg.setAttribute("height", String(height));
    const foreignObject = document.createElementNS(svg.namespaceURI, "foreignObject");
    foreignObject.setAttribute("width", "100%");
    foreignObject.setAttribute("height", "100%");
    foreignObject.appendChild(content);
    svg.appendChild(foreignObject);
    // Blob URLs for SVG foreignObject taint Canvas in Chromium, which prevents graph export.
    const image = new Image();
    image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
    await image.decode();
    const scale = Math.min(
      window.devicePixelRatio || 1,
      2,
      8192 / Math.max(width, height),
      Math.sqrt(12_000_000 / (width * height)),
    );
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.ceil(width * scale));
    canvas.height = Math.max(1, Math.ceil(height * scale));
    canvas.getContext("2d")?.drawImage(image, 0, 0, canvas.width, canvas.height);
    return snapshotLatexCanvas(canvas, width, height);
  } finally {
    content.remove();
  }
}

export async function snapshotLatexCanvas(canvas: HTMLCanvasElement, width: number, height: number) {
  const blob = await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((result) => (result ? resolve(result) : reject(new Error("无法导出 LaTeX 预览。"))));
  });
  const image = await loadLatexImage(blob);
  image.width = width;
  image.height = height;
  return image;
}

async function loadLatexImage(blob: Blob): Promise<HTMLImageElement> {
  const url = URL.createObjectURL(blob);
  try {
    const image = new Image();
    image.src = url;
    await image.decode();
    return image;
  } finally {
    URL.revokeObjectURL(url);
  }
}
