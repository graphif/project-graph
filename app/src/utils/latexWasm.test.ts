// @vitest-environment jsdom

import { afterEach, expect, it, vi } from "vitest";
import { compileDocument } from "./latexWasm";

afterEach(() => vi.unstubAllGlobals());

it("terminates a canceled engine and immediately serves the next compile", async () => {
  const workers: TestWorker[] = [];
  const compiling = vi.fn();
  class TestWorker extends EventTarget {
    terminate = vi.fn();
    private waits: boolean;

    constructor() {
      super();
      this.waits = workers.length === 0;
      workers.push(this);
      queueMicrotask(() => this.reply({ result: "ok" }));
    }

    postMessage({ cmd }: { cmd: string }) {
      if (cmd === "writefile") queueMicrotask(() => this.reply({ cmd, result: "ok" }));
      if (cmd === "compilelatex" || cmd === "compilepdf") {
        compiling(cmd);
        if (!this.waits) {
          queueMicrotask(() => this.reply({ cmd: "compile", result: "ok", pdf: new Uint8Array([1]).buffer }));
        }
      }
    }

    private reply(data: unknown) {
      this.dispatchEvent(new MessageEvent("message", { data }));
    }
  }
  vi.stubGlobal("Worker", TestWorker);

  const controller = new AbortController();
  const first = compileDocument("canceled formula", controller.signal);
  const aborted = expect(first).rejects.toMatchObject({ name: "AbortError" });
  await vi.waitFor(() => expect(compiling).toHaveBeenCalledWith("compilelatex"));
  const order: string[] = [];
  const next = compileDocument("next formula").then((pdf) => {
    order.push("canvas");
    return pdf;
  });
  const queued = new AbortController();
  const hidden = compileDocument("hidden formula", queued.signal);
  const removed = expect(hidden).rejects.toMatchObject({ name: "AbortError" });
  queued.abort();
  const preview = compileDocument("editor preview", undefined, true).then(() => order.push("preview"));
  controller.abort();
  await aborted;
  await removed;
  await preview;
  await expect(next).resolves.toHaveProperty("byteLength", 1);
  expect(order).toEqual(["preview", "canvas"]);
  expect(workers[0].terminate).toHaveBeenCalledOnce();
  expect(compiling.mock.calls).toEqual([
    ["compilelatex"],
    ["compilelatex"],
    ["compilepdf"],
    ["compilelatex"],
    ["compilepdf"],
  ]);
});
