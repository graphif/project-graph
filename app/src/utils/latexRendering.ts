import { extractLatexSource } from "@/utils/latex";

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

export async function waitForLatex<T>(work: Promise<T>, signal?: AbortSignal): Promise<T> {
  if (!signal) return work;
  let cancel: (() => void) | undefined;
  const aborted = new Promise<never>((_, reject) => {
    cancel = () => reject(signal.reason);
    if (signal.aborted) cancel();
    else signal.addEventListener("abort", cancel, { once: true });
  });
  try {
    return await Promise.race([work, aborted]);
  } finally {
    if (cancel) signal.removeEventListener("abort", cancel);
  }
}

let snapshotQueue: Promise<unknown> = Promise.resolve();
let mathWorker: Worker | undefined;
let workerUnavailable = false;

// Only the serial canvas queue uses this worker. Live previews never wait for it.
async function prepareMath(
  options: LatexRenderOptions,
  fallback: BrowserRenderer,
  signal: AbortSignal,
): Promise<BrowserRenderer> {
  if (workerUnavailable || typeof Worker === "undefined") return fallback;
  const parts = options.kind === "formula" ? [{ kind: "display", source: options.source }] : splitLatex(options.source);
  const formulas = parts.filter((part) => part.kind !== "plain").map((part) => [part.source, part.kind === "display"]);
  if (!formulas.length) return fallback;
  try {
    const worker = (mathWorker ??= new Worker(new URL("./latexMath.worker.ts", import.meta.url), { type: "module" }));
    const result = await new Promise<{ output: string[]; error?: string }>((resolve, reject) => {
      const timeout = window.setTimeout(() => {
        signal.removeEventListener("abort", abort);
        reject(new Error("MathJax worker timeout"));
      }, 15000);
      const abort = () => {
        window.clearTimeout(timeout);
        worker.terminate();
        if (mathWorker === worker) mathWorker = undefined;
        reject(signal.reason);
      };
      signal.addEventListener("abort", abort, { once: true });
      if (signal.aborted) {
        abort();
        return;
      }
      worker.onmessage = ({ data }) => {
        window.clearTimeout(timeout);
        signal.removeEventListener("abort", abort);
        resolve(data);
      };
      worker.onerror = (event) => {
        event.preventDefault();
        window.clearTimeout(timeout);
        signal.removeEventListener("abort", abort);
        reject(new Error(event.message));
      };
      worker.onmessageerror = (event) => {
        window.clearTimeout(timeout);
        signal.removeEventListener("abort", abort);
        reject(event);
      };
      worker.postMessage({ ...parsePreamble(options.preamble), preamble: options.preamble, formulas });
    });
    if (result.error) throw new SyntaxError(result.error);
    let index = 0;
    return () => result.output[index++];
  } catch (error) {
    signal.throwIfAborted();
    if (error instanceof SyntaxError) throw error;
    mathWorker?.terminate();
    mathWorker = undefined;
    workerUnavailable = true;
    return fallback;
  }
}
const snapshotCache = new Map<string, HTMLImageElement>();
const maxCachedSnapshots = 32;
const inFlight = new Map<string, { controller: AbortController; users: number; work: Promise<HTMLImageElement> }>();
let mathJaxRenderer: { preamble: string; render: BrowserRenderer } | undefined;

function getCachedSnapshot(key: string) {
  const image = snapshotCache.get(key);
  if (image) {
    snapshotCache.delete(key);
    snapshotCache.set(key, image);
  }
  return image;
}

export function renderLatexPreview(options: LatexRenderOptions, signal?: AbortSignal) {
  return renderLatex(options, (resolved, render) => createBrowserContent(resolved, render), signal, true);
}

export async function renderLatexSvgImage(options: LatexRenderOptions, signal?: AbortSignal) {
  signal?.throwIfAborted();
  const key = JSON.stringify(options);
  let task = inFlight.get(key);
  if (!task) {
    const controller = new AbortController();
    const work = createSnapshot(options, controller.signal).finally(() => {
      if (inFlight.get(key)?.controller === controller) inFlight.delete(key);
    });
    task = { controller, users: 0, work };
    inFlight.set(key, task);
  }
  task.users++;
  try {
    return await waitForLatex(task.work, signal);
  } finally {
    if (--task.users === 0 && inFlight.get(key) === task) {
      inFlight.delete(key);
      task.controller.abort();
    }
  }
}

function createSnapshot(options: LatexRenderOptions, signal: AbortSignal) {
  return renderLatex(
    options,
    (resolved, render) => {
      const key = JSON.stringify([
        resolved.source,
        resolved.kind,
        resolved.preamble,
        resolved.fontFamily,
        resolved.fontWeight,
        resolved.fontSize,
        resolved.color,
        resolved.width,
      ]);
      const cached = getCachedSnapshot(key);
      if (cached) return cached;
      const snapshot = snapshotQueue.then(async () => {
        signal?.throwIfAborted();
        const queuedResult = getCachedSnapshot(key);
        if (queuedResult) return queuedResult;
        await new Promise<void>((resolve) => {
          if (typeof window.requestIdleCallback === "function") {
            window.requestIdleCallback(() => resolve(), { timeout: 100 });
          } else {
            window.setTimeout(resolve, 16);
          }
        });
        signal?.throwIfAborted();
        const prepared = await prepareMath(resolved, render, signal);
        signal.throwIfAborted();
        const image = await browserContentToSvgImage(createBrowserContent(resolved, prepared));
        if (key.length + image.src.length <= 96 * 1024 && image.width * image.height <= 512 * 512) {
          if (snapshotCache.size === maxCachedSnapshots) {
            const oldest = snapshotCache.keys().next();
            if (!oldest.done) snapshotCache.delete(oldest.value);
          }
          snapshotCache.set(key, image);
        }
        signal?.throwIfAborted();
        return image;
      });
      snapshotQueue = snapshot.catch(() => undefined);
      return snapshot;
    },
    signal,
  );
}

async function renderLatex<T extends HTMLElement>(
  options: LatexRenderOptions,
  display: (resolved: LatexRenderOptions, render: BrowserRenderer) => T | Promise<T>,
  signal?: AbortSignal,
  preview = false,
): Promise<HTMLImageElement | T> {
  if (options.kind === "formula") {
    const formula = extractLatexSource(options.source);
    if (formula !== null) options = { ...options, source: formula };
  }
  const textOnly = options.kind === "text" && !hasLatexContent(options.source);
  const sourcePreamble = textOnly ? "" : options.preamble;
  const preamble = parsePreamble(sourcePreamble);
  if (preamble) {
    try {
      signal?.throwIfAborted();
      if (mathJaxRenderer?.preamble !== sourcePreamble) {
        const { createMathJaxRenderer } = await import("@/utils/latexMathJax");
        signal?.throwIfAborted();
        mathJaxRenderer = {
          preamble: sourcePreamble,
          render: createMathJaxRenderer(preamble.macros, preamble.packages),
        };
      }
      return await display(options, mathJaxRenderer.render);
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
      if (!sourcePreamble.trim() && /undefined control sequence\s+\\vardelta\b/i.test(error.message)) {
        throw new SyntaxError(String.raw`\vardelta → \delta / \Delta`, { cause: error });
      }
      if (!/undefined control sequence|unknown environment|requires XeLaTeX/i.test(error.message)) throw error;
    }
  }
  if (signal) await new Promise((resolve) => window.setTimeout(resolve, 300));
  signal?.throwIfAborted();
  return renderWithXeLatex(options, signal, preview);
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
    ["color", "color"],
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
      };
}

async function renderWithXeLatex(
  options: LatexRenderOptions,
  signal?: AbortSignal,
  preview = false,
): Promise<HTMLImageElement> {
  const { renderXeLatexSvg } = await import("@/utils/latexWasm");
  return renderXeLatexSvg(buildLatexDocument(options), options.fontSize, options.color, signal, preview);
}

// The standalone SVG does not inherit the app's reset for inline SVG elements.
const latexLayout = `
.pg-latex mjx-container[display="true"] { display: block; margin: 0.35em 0; }
.pg-latex mjx-container > svg { display: block; }
`;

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

async function browserContentToSvgImage(content: HTMLDivElement): Promise<HTMLImageElement> {
  Object.assign(content.style, { position: "fixed", left: "-99999px", top: "0", visibility: "hidden" });
  document.body.append(content);
  try {
    await document.fonts.ready;
    // MathJax uses ex units, which can resolve differently inside a scaled SVG image.
    // Resolve the outer formula boxes in the same layout used to measure the text.
    const properties = ["vertical-align", "min-width", "margin-left", "margin-right"];
    const formulaBoxes = Array.from(content.querySelectorAll<SVGSVGElement>("mjx-container > svg"), (svg) => {
      const { width, height } = svg.getBoundingClientRect();
      const style = getComputedStyle(svg);
      const lengths = properties
        .filter((property) => svg.style.getPropertyValue(property))
        .map((property) => [property, style.getPropertyValue(property)] as const);
      const container = svg.parentElement;
      const containerMinWidth = container?.style.minWidth ? getComputedStyle(container).minWidth : "";
      return { svg, width, height, lengths, container, containerMinWidth };
    });
    for (const { svg, width, height, lengths, container, containerMinWidth } of formulaBoxes) {
      if (width > 0 && height > 0) {
        svg.setAttribute("width", String(width));
        svg.setAttribute("height", String(height));
      }
      for (const [property, value] of lengths) {
        if (value.endsWith("px")) svg.style.setProperty(property, value);
      }
      if (container && containerMinWidth.endsWith("px")) container.style.minWidth = containerMinWidth;
    }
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
    svg.setAttribute("viewBox", `0 0 ${width} ${height}`);
    const foreignObject = document.createElementNS(svg.namespaceURI, "foreignObject");
    foreignObject.setAttribute("width", "100%");
    foreignObject.setAttribute("height", "100%");
    foreignObject.appendChild(content);
    svg.appendChild(foreignObject);
    return loadLatexSvgImage(svg, width, height);
  } finally {
    content.remove();
  }
}

export async function loadLatexSvgImage(svg: SVGSVGElement, width: number, height: number): Promise<HTMLImageElement> {
  svg.setAttribute("width", String(width));
  svg.setAttribute("height", String(height));
  const image = new Image();
  // Chromium keeps a data URL with foreignObject origin-clean for Canvas/PNG export.
  image.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(svg))}`;
  await image.decode();
  return image;
}
