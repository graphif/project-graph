const packageFiles = new Map();
const NativeRequest = self.XMLHttpRequest;

self.addEventListener("message", (event) => {
  if (event.data.cmd !== "cachepackage") return;
  packageFiles.set(event.data.url, { fileId: event.data.fileId, bytes: event.data.bytes });
  event.stopImmediatePropagation();
});

// SwiftLaTeX uses synchronous XHR. The host can retry a failed request asynchronously
// and provide the bytes to the next compilation without restarting the engines.
self.XMLHttpRequest = class extends NativeRequest {
  open(method, url, ...options) {
    this.packageUrl = url;
    this.packageFile = packageFiles.get(url);
    return super.open(method, url, ...options);
  }

  send(...args) {
    if (this.packageFile) return;
    try {
      return super.send(...args);
    } catch (error) {
      self.postMessage({ cmd: "packageunavailable", url: this.packageUrl });
      throw error;
    }
  }

  get status() {
    return this.packageFile ? 200 : super.status;
  }

  get response() {
    return this.packageFile?.bytes ?? super.response;
  }

  getResponseHeader(name) {
    if (this.packageFile && name.toLowerCase() === "fileid") return this.packageFile.fileId;
    return super.getResponseHeader(name);
  }
};

const engine = new URL(self.location.href).searchParams.get("engine");
if (engine === "swiftlatexxetex.js" || engine === "swiftlatexdvipdfm.js") {
  importScripts(engine);
}
