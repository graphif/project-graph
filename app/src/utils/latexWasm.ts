import { snapshotLatexCanvas } from "@/utils/latexRendering";
import { getDocument, GlobalWorkerOptions } from "pdfjs-dist";
import pdfWorkerUrl from "pdfjs-dist/build/pdf.worker.min.mjs?url";

GlobalWorkerOptions.workerSrc = pdfWorkerUrl;

const engineRoot = new URL(`${import.meta.env.BASE_URL}latex-engine/`, document.baseURI);
const packageServer = "https://texlive.texlyre.org/";
const maximumRenderSize = 8192;
const cMapUrls = import.meta.glob<string>("../../node_modules/pdfjs-dist/cmaps/*.bcmap", {
  import: "default",
  query: "?url",
});

class LatexCMapReader {
  async fetch({ name }: { name: string }) {
    const load = cMapUrls[`../../node_modules/pdfjs-dist/cmaps/${name}.bcmap`];
    if (!load) throw new Error(`找不到 PDF 字符映射 ${name}。`);
    const response = await fetch(await load());
    if (!response.ok) throw new Error(`无法加载 PDF 字符映射 ${name}。`);
    return { cMapData: new Uint8Array(await response.arrayBuffer()), isCompressed: true };
  }
}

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
const packageDownloads = new Map<string, Promise<{ fileId: string; bytes: ArrayBuffer }>>();
let compilationQueue: Promise<unknown> = Promise.resolve();

function waitForEngine(
  worker: Worker,
  accept: (response: EngineResponse) => boolean,
  run?: () => void,
): Promise<EngineResponse> {
  return new Promise((resolve, reject) => {
    const timeout = window.setTimeout(() => {
      cleanup();
      reject(new Error("XeLaTeX 编译超时，请检查网络和宏包名称后重试。"));
    }, 120_000);
    const cleanup = () => {
      window.clearTimeout(timeout);
      worker.removeEventListener("message", onMessage);
      worker.removeEventListener("error", onError);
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
    worker.addEventListener("message", onMessage);
    worker.addEventListener("error", onError);
    run?.();
  });
}

function post(worker: Worker, command: EngineCommand) {
  worker.postMessage(command);
}

function getEngine(file: string) {
  let engine = engines.get(file);
  if (!engine) {
    const workerUrl = new URL("worker.js", engineRoot);
    workerUrl.searchParams.set("engine", file);
    const worker = new Worker(workerUrl);
    engine = waitForEngine(worker, (response) => response.cmd === undefined)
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
): Promise<ArrayBuffer> {
  const worker = await getEngine(engine);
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
      post(worker, { cmd: "flushcache" });
      const written = await waitForEngine(
        worker,
        (result) => result.cmd === "writefile",
        () =>
          post(worker, { cmd: "writefile", url: inputName, src: typeof src === "string" ? src : new Uint8Array(src) }),
      );
      if (written.result !== "ok") throw new Error("无法将节点源码写入内置 XeLaTeX 引擎。");
      return waitForEngine(
        worker,
        (result) => result.cmd === "compile",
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
          const file = await downloadPackage(url);
          post(worker, { cmd: "cachepackage", url, ...file });
        }),
      );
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

function compileDocument(source: string, signal?: AbortSignal): Promise<ArrayBuffer> {
  const cached = compilations.get(source);
  if (cached) return Promise.resolve(cached);
  const compilation = compilationQueue.then(async () => {
    signal?.throwIfAborted();
    const completed = compilations.get(source);
    if (completed) return completed;
    const xdv = await runEngine("swiftlatexxetex.js", "node.tex", source, "compilelatex");
    signal?.throwIfAborted();
    const pdf = await runEngine("swiftlatexdvipdfm.js", "node.xdv", xdv, "compilepdf");
    compilations.set(source, pdf);
    if (compilations.size > 32) compilations.delete(compilations.keys().next().value!);
    return pdf;
  });
  compilationQueue = compilation.catch(() => undefined);
  return compilation;
}

export async function renderLatexPdf(
  source: string,
  fontSize: number,
  color: string,
  signal?: AbortSignal,
): Promise<HTMLImageElement> {
  const pdfBytes = await compileDocument(source, signal);
  signal?.throwIfAborted();
  const task = getDocument({
    data: new Uint8Array(pdfBytes.slice(0)),
    isEvalSupported: false,
    CMapReaderFactory: LatexCMapReader,
  });
  try {
    const pdf = await task.promise;
    if (pdf.numPages > 32) throw new Error("单个节点最多预览 32 页。");
    const pages = await Promise.all(Array.from({ length: pdf.numPages }, (_, index) => pdf.getPage(index + 1)));
    const baseScale = fontSize / 10;
    const viewports = pages.map((page) => page.getViewport({ scale: baseScale }));
    const width = Math.max(1, Math.ceil(Math.max(...viewports.map((viewport) => viewport.width))));
    const height = Math.max(
      1,
      viewports.reduce((sum, viewport) => sum + Math.ceil(viewport.height), 0),
    );
    const renderScale = Math.min(
      2,
      maximumRenderSize / Math.max(width, height),
      Math.sqrt(12_000_000 / (width * height)),
    );
    const canvas = document.createElement("canvas");
    canvas.width = Math.max(1, Math.ceil(width * renderScale));
    canvas.height = Math.max(1, Math.ceil(height * renderScale));
    const context = canvas.getContext("2d");
    if (!context) throw new Error("无法创建 LaTeX 预览。");

    let top = 0;
    const pageCanvas = document.createElement("canvas");
    for (const page of pages) {
      const viewport = page.getViewport({ scale: baseScale * renderScale });
      pageCanvas.width = Math.max(1, Math.ceil(viewport.width));
      pageCanvas.height = Math.max(1, Math.ceil(viewport.height));
      await page.render({ canvas: pageCanvas, viewport, background: "rgba(0,0,0,0)" }).promise;
      context.drawImage(pageCanvas, 0, Math.round(top));
      top += viewport.height;
    }
    // Keep explicit TeX colors and replace default black ink with the canvas theme color.
    const ink = document.createElement("canvas").getContext("2d")!;
    ink.fillStyle = color;
    ink.fillRect(0, 0, 1, 1);
    const [red, green, blue, opacity] = ink.getImageData(0, 0, 1, 1).data;
    const pixels = context.getImageData(0, 0, canvas.width, canvas.height);
    for (let index = 0; index < pixels.data.length; index += 4) {
      if (pixels.data[index] === 0 && pixels.data[index + 1] === 0 && pixels.data[index + 2] === 0) {
        pixels.data[index] = red;
        pixels.data[index + 1] = green;
        pixels.data[index + 2] = blue;
        pixels.data[index + 3] *= opacity / 255;
      }
    }
    context.putImageData(pixels, 0, 0);
    return await snapshotLatexCanvas(canvas, width, height);
  } finally {
    await task.destroy();
  }
}
