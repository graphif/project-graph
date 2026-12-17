import { loadLatexSvgImage, waitForLatex } from "@/utils/latexRendering";

const engineRoot = new URL(`${import.meta.env.BASE_URL}latex-engine/`, document.baseURI);
const packageServer = "https://texlive.texlyre.org/";
const svgNamespace = "http://www.w3.org/2000/svg";
type VectorPage = { svg: string; width: number; height: number };

type EngineResponse = {
  cmd?: string;
  result: "ok" | "failed";
  pdf?: ArrayBuffer;
  log?: string;
  url?: string;
};

type EngineCommand =
  | { cmd: "settexliveurl" | "setmainfile"; url: string }
  | { cmd: "writefile"; url: string; src: string | Uint8Array }
  | { cmd: "cachepackage"; url: string; fileId: string; bytes: ArrayBuffer }
  | { cmd: "compilelatex" | "compilepdf" | "flushcache" };

const engines = new Map<string, Promise<Worker>>();
const compilations = new Map<string, ArrayBuffer>();
const vectorPages = new WeakMap<ArrayBuffer, Promise<VectorPage[]>>();
const packageDownloads = new Map<string, Promise<{ fileId: string; bytes: ArrayBuffer }>>();
const compilationQueue: Array<() => Promise<void>> = [];
let compiling = false;

async function drainCompilations() {
  if (compiling) return;
  compiling = true;
  try {
    while (compilationQueue.length) await compilationQueue.shift()!();
  } finally {
    compiling = false;
  }
}

function waitForEngine(
  worker: Worker,
  accept: (response: EngineResponse) => boolean,
  signal?: AbortSignal,
  run?: () => void,
): Promise<EngineResponse> {
  return new Promise((resolve, reject) => {
    signal?.throwIfAborted();
    const timeout = window.setTimeout(() => {
      cleanup();
      reject(new Error("XeLaTeX 编译超时，请检查网络和宏包名称后重试。"));
    }, 120_000);
    const cleanup = () => {
      window.clearTimeout(timeout);
      worker.removeEventListener("message", onMessage);
      worker.removeEventListener("error", onError);
      signal?.removeEventListener("abort", abort);
    };
    const onMessage = (event: MessageEvent<EngineResponse>) => {
      if (!accept(event.data)) return;
      cleanup();
      resolve(event.data);
    };
    const onError = (event: ErrorEvent) => {
      cleanup();
      reject(new Error(event.message || "无法加载内置 XeLaTeX 引擎。"));
    };
    const abort = () => {
      cleanup();
      reject(signal?.reason);
    };
    worker.addEventListener("message", onMessage);
    worker.addEventListener("error", onError);
    signal?.addEventListener("abort", abort, { once: true });
    try {
      run?.();
    } catch (error) {
      cleanup();
      reject(error);
    }
  });
}

function post(worker: Worker, command: EngineCommand) {
  worker.postMessage(command);
}

function getEngine(file: string, signal?: AbortSignal) {
  let engine = engines.get(file);
  if (!engine) {
    const workerUrl = new URL("worker.js", engineRoot);
    workerUrl.searchParams.set("engine", file);
    const worker = new Worker(workerUrl);
    engine = waitForEngine(worker, (response) => response.cmd === undefined, signal)
      .then((response) => {
        if (response.result !== "ok") throw new Error("无法启动内置 XeLaTeX 引擎。");
        post(worker, { cmd: "settexliveurl", url: packageServer });
        return worker;
      })
      .catch((error: unknown) => {
        worker.terminate();
        engines.delete(file);
        throw error;
      });
    engines.set(file, engine);
  }
  return engine;
}

function downloadPackage(url: string) {
  let download = packageDownloads.get(url);
  if (!download) {
    download = (async () => {
      for (let attempt = 0; attempt < 3; attempt++) {
        try {
          const response = await fetch(url, { signal: AbortSignal.timeout(30_000) });
          const fileId = response.headers.get("fileid");
          if (!response.ok || !fileId || !/^[\w.+-]+$/.test(fileId)) {
            throw new Error(`无法加载宏包文件 ${decodeURIComponent(new URL(url).pathname.split("/").pop() || "")}`);
          }
          return { fileId, bytes: await response.arrayBuffer() };
        } catch (error) {
          if (attempt === 2) throw error;
          await new Promise((resolve) => window.setTimeout(resolve, (attempt + 1) * 500));
        }
      }
      throw new Error("无法从宏包服务器获取文件。");
    })();
    packageDownloads.set(url, download);
    void download.catch(() => packageDownloads.delete(url));
  }
  return download;
}

async function runEngine(
  engine: string,
  inputName: string,
  src: string | ArrayBuffer,
  compile: "compilelatex" | "compilepdf",
  signal?: AbortSignal,
): Promise<ArrayBuffer> {
  signal?.throwIfAborted();
  const worker = await getEngine(engine, signal);
  const deadline = Date.now() + 90_000;
  const unavailable = new Set<string>();
  const onMessage = ({ data }: MessageEvent<EngineResponse>) => {
    if (data.cmd === "packageunavailable" && data.url?.startsWith(`${packageServer}xetex/`)) {
      unavailable.add(data.url);
    }
  };
  worker.addEventListener("message", onMessage);
  let response: EngineResponse;
  try {
    const request = async () => {
      signal?.throwIfAborted();
      post(worker, { cmd: "flushcache" });
      const written = await waitForEngine(
        worker,
        (result) => result.cmd === "writefile",
        signal,
        () =>
          post(worker, { cmd: "writefile", url: inputName, src: typeof src === "string" ? src : new Uint8Array(src) }),
      );
      if (written.result !== "ok") throw new Error("无法将节点源码写入内置 XeLaTeX 引擎。");
      return waitForEngine(
        worker,
        (result) => result.cmd === "compile",
        signal,
        () => {
          post(worker, { cmd: "setmainfile", url: inputName });
          post(worker, { cmd: compile });
        },
      );
    };
    const retried = new Set<string>();
    response = await request();
    while (response.result !== "ok" && unavailable.size && retried.size < 32 && Date.now() < deadline) {
      const failedFiles = Array.from(unavailable).filter((url) => !retried.has(url));
      if (!failedFiles.length) break;
      unavailable.clear();
      const results = await Promise.allSettled(
        failedFiles.map(async (url) => {
          retried.add(url);
          const file = await waitForLatex(downloadPackage(url), signal);
          signal?.throwIfAborted();
          post(worker, { cmd: "cachepackage", url, ...file });
        }),
      );
      signal?.throwIfAborted();
      if (results.every((result) => result.status === "rejected")) break;
      response = await request();
    }
  } catch (error) {
    worker.terminate();
    engines.delete(engine);
    throw error;
  } finally {
    worker.removeEventListener("message", onMessage);
  }
  if (response.result !== "ok" || !response.pdf?.byteLength) {
    const lines = response.log?.trim().split("\n") ?? [];
    const errorLine = lines.findIndex((line) => line.startsWith("!"));
    const detail = errorLine < 0 ? lines.slice(-6) : lines.slice(errorLine, errorLine + 5);
    throw new Error(detail.join("\n").trim() || "XeLaTeX 未生成输出。");
  }
  return response.pdf;
}

export async function compileDocument(source: string, signal?: AbortSignal, preview = false): Promise<ArrayBuffer> {
  signal?.throwIfAborted();
  const cached = compilations.get(source);
  if (cached) return Promise.resolve(cached);
  const compile = async () => {
    signal?.throwIfAborted();
    const completed = compilations.get(source);
    if (completed) return completed;
    const xdv = await runEngine("swiftlatexxetex.js", "node.tex", source, "compilelatex", signal);
    signal?.throwIfAborted();
    const pdf = await runEngine("swiftlatexdvipdfm.js", "node.xdv", xdv, "compilepdf", signal);
    compilations.set(source, pdf);
    let bytes = 0;
    for (const pdf of compilations.values()) bytes += pdf.byteLength;
    for (const [key, pdf] of compilations) {
      if (compilations.size <= 32 && bytes <= 16 * 1024 * 1024) break;
      compilations.delete(key);
      bytes -= pdf.byteLength;
    }
    return pdf;
  };
  const compilation = new Promise<ArrayBuffer>((resolve, reject) => {
    const run = async () => {
      signal?.removeEventListener("abort", cancel);
      await compile().then(resolve, reject);
    };
    const cancel = () => {
      const index = compilationQueue.indexOf(run);
      if (index >= 0) compilationQueue.splice(index, 1);
      reject(signal?.reason);
    };
    signal?.addEventListener("abort", cancel, { once: true });
    if (preview) compilationQueue.unshift(run);
    else compilationQueue.push(run);
    void drainCompilations();
  });
  return waitForLatex(compilation, signal);
}

async function convertPdfToSvg(pdfBytes: ArrayBuffer): Promise<VectorPage[]> {
  const { Buffer, Document, DocumentWriter, Matrix } = await import("mupdf");
  const pdf = Document.openDocument(pdfBytes, "application/pdf");
  try {
    const count = pdf.countPages();
    if (count > 32) throw new Error("单个节点最多预览 32 页。");
    const pages: VectorPage[] = [];
    const decoder = new TextDecoder();
    for (let index = 0; index < count; index++) {
      if (index > 0) await new Promise((resolve) => window.setTimeout(resolve, 0));
      const page = pdf.loadPage(index);
      const buffer = new Buffer();
      try {
        const [left, top, right, bottom] = page.getBounds();
        const width = right - left;
        const height = bottom - top;
        const writer = new DocumentWriter(buffer, "svg", "text=path");
        try {
          const device = writer.beginPage([0, 0, width, height]);
          try {
            page.runPageContents(device, Matrix.translate(-left, -top));
            writer.endPage();
            writer.close();
          } finally {
            device.destroy();
          }
          pages.push({ svg: decoder.decode(buffer.asUint8Array()), width, height });
        } finally {
          writer.destroy();
        }
      } finally {
        buffer.destroy();
        page.destroy();
      }
    }
    return pages;
  } finally {
    pdf.destroy();
  }
}

function getVectorPages(pdf: ArrayBuffer) {
  let pending = vectorPages.get(pdf);
  if (!pending) {
    pending = convertPdfToSvg(pdf);
    vectorPages.set(pdf, pending);
    void pending.catch(() => vectorPages.delete(pdf));
  }
  return pending;
}

export async function renderXeLatexSvg(
  source: string,
  fontSize: number,
  color: string,
  signal?: AbortSignal,
  preview = false,
): Promise<HTMLImageElement> {
  const pdf = await compileDocument(source, signal, preview);
  signal?.throwIfAborted();
  const pages = await getVectorPages(pdf);
  signal?.throwIfAborted();
  const svg = document.createElementNS(svgNamespace, "svg");
  svg.setAttribute("fill", color);
  const scale = fontSize / 10;
  const parser = new DOMParser();
  let width = 1;
  let height = 0;
  for (const [index, page] of pages.entries()) {
    const root = parser.parseFromString(page.svg, "image/svg+xml").documentElement;
    if (root.localName !== "svg" || root.namespaceURI !== svgNamespace) throw new Error("无法读取 LaTeX 矢量页面。");
    for (const element of [root, ...root.querySelectorAll("*")]) {
      if (element.id) element.id = `p${index}-${element.id}`;
      for (const attribute of Array.from(element.attributes)) {
        if (attribute.localName === "href" && attribute.value.startsWith("#")) {
          attribute.value = `#p${index}-${attribute.value.slice(1)}`;
        } else if (attribute.value.includes("url(#")) {
          attribute.value = attribute.value.replaceAll("url(#", `url(#p${index}-`);
        } else if (
          (attribute.localName === "fill" || attribute.localName === "stroke") &&
          /^(?:#000(?:000)?|black)$/i.test(attribute.value) &&
          !element.closest("mask")
        ) {
          attribute.value = color;
        }
      }
    }
    root.setAttribute("y", String(height));
    root.setAttribute("width", String(page.width * scale));
    root.setAttribute("height", String(page.height * scale));
    svg.appendChild(document.importNode(root, true));
    width = Math.max(width, page.width * scale);
    height += Math.ceil(page.height * scale);
  }
  const logicalWidth = Math.ceil(width);
  const logicalHeight = Math.max(height, 1);
  svg.setAttribute("viewBox", `0 0 ${logicalWidth} ${logicalHeight}`);
  return loadLatexSvgImage(svg, logicalWidth, logicalHeight);
}
