import { Project, service } from "@/core/Project";
import { Settings } from "@/core/service/Settings";
import { activeTabAtom, store } from "@/state";
import { Vector } from "@graphif/data-structures";

/**
 * 将Canvas标签和里面的ctx捏在一起封装成一个类
 */
@service("canvas")
export class Canvas {
  ctx: CanvasRenderingContext2D;
  private resizeObserver?: ResizeObserver;
  private unwatchBackground?: () => void;
  private readonly eventController = new AbortController();

  constructor(
    private readonly project: Project,
    public element: HTMLCanvasElement = document.createElement("canvas"),
  ) {
    const { signal } = this.eventController;
    element.tabIndex = -1;
    element.style.touchAction = "none";
    element.addEventListener("contextlost", () => this.project.renderer.requestRedraw(), { signal });
    element.addEventListener(
      "contextrestored",
      () => {
        this.ctx.imageSmoothingEnabled = Settings.antialiasing !== "disabled";
        if (Settings.antialiasing !== "disabled") this.ctx.imageSmoothingQuality = Settings.antialiasing;
        this.project.renderer.requestRedraw();
        this.project.renderer.tick();
        this.project.loop();
      },
      { signal },
    );
    // 鼠标移动到画布上开始tick
    element.addEventListener(
      "mousemove",
      () => {
        if (document.querySelector("[data-radix-popper-content-wrapper]")) {
          // workaround: 解决菜单栏弹出后鼠标移动到canvas区域，导致菜单自动关闭的问题
          return;
        }
        this.project.loop();
      },
      { signal },
    );
    // 重定向键盘事件
    element.addEventListener("focus", () => element.blur(), { signal });
    const shouldRedirectKeyboardEvent = () =>
      store.get(activeTabAtom) === this.project &&
      !(
        document.activeElement?.tagName === "INPUT" ||
        document.activeElement?.tagName === "TEXTAREA" ||
        document.activeElement?.getAttribute("contenteditable") === "true"
      );
    window.addEventListener(
      "keydown",
      (event) => {
        // 在窗口层面拦截浏览器默认快捷键，避免触发系统/浏览器查找/搜索等行为
        // 必须在 shouldRedirectKeyboardEvent 判断之前执行，否则输入框聚焦时会被跳过
        const key = event.key;
        if (
          (event.ctrlKey && (key === "f" || key === "F" || key === "g" || key === "G" || key === "r" || key === "R")) ||
          key === "F3" ||
          key === "F5" ||
          key === "F7"
        ) {
          event.preventDefault();
        }
        if (!shouldRedirectKeyboardEvent()) return;
        if (project.isRunning) {
          element.dispatchEvent(
            new KeyboardEvent("keydown", {
              key: event.key,
              altKey: event.altKey,
              ctrlKey: event.ctrlKey,
              shiftKey: event.shiftKey,
              metaKey: event.metaKey,
            }),
          );
        }
      },
      { signal },
    );
    window.addEventListener(
      "keyup",
      (event) => {
        if (!shouldRedirectKeyboardEvent()) {
          this.project.controller.pressingKeySet.clear();
          return;
        }
        if (project.isRunning) {
          element.dispatchEvent(
            new KeyboardEvent("keyup", {
              key: event.key,
              altKey: event.altKey,
              ctrlKey: event.ctrlKey,
              shiftKey: event.shiftKey,
              metaKey: event.metaKey,
            }),
          );
        }
      },
      { signal },
    );
    // 失焦时清空按下的按键
    window.addEventListener(
      "blur",
      () => {
        this.project.controller.pressingKeySet.clear();
      },
      { signal },
    );
    this.ctx = element.getContext("2d")!;
    if (Settings.antialiasing === "disabled") {
      this.ctx.imageSmoothingEnabled = false;
    } else {
      this.ctx.imageSmoothingQuality = Settings.antialiasing;
    }
  }

  mount(wrapper: HTMLDivElement) {
    this.unmount();
    const syncBackground = () => {
      wrapper.toggleAttribute(
        "data-pg-opaque-canvas",
        Settings.windowBackgroundAlpha === 1 && !Settings.isStealthModeEnabled,
      );
    };
    const unwatchOpacity = Settings.watch("windowBackgroundAlpha", syncBackground);
    const unwatchStealth = Settings.watch("isStealthModeEnabled", syncBackground);
    this.unwatchBackground = () => {
      unwatchOpacity();
      unwatchStealth();
      wrapper.removeAttribute("data-pg-opaque-canvas");
    };
    wrapper.innerHTML = "";
    wrapper.appendChild(this.element);
    this.project.renderer.resizeWindow(wrapper.clientWidth, wrapper.clientHeight);
    // 监听画布大小变化
    this.resizeObserver = new ResizeObserver(() => {
      this.project.renderer.resizeWindow(wrapper.clientWidth, wrapper.clientHeight);
    });
    this.resizeObserver.observe(wrapper);
  }

  clientToView(clientX: number, clientY: number) {
    const rect = this.element.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return new Vector(clientX - rect.left, clientY - rect.top);
    return new Vector(
      ((clientX - rect.left) * this.element.clientWidth) / rect.width,
      ((clientY - rect.top) * this.element.clientHeight) / rect.height,
    );
  }

  viewToClient(location: Vector) {
    const rect = this.element.getBoundingClientRect();
    const scale = this.viewToClientScale();
    return new Vector(rect.left + location.x * scale.x, rect.top + location.y * scale.y);
  }

  viewToClientScale() {
    const rect = this.element.getBoundingClientRect();
    return new Vector(
      this.element.clientWidth === 0 ? 1 : rect.width / this.element.clientWidth,
      this.element.clientHeight === 0 ? 1 : rect.height / this.element.clientHeight,
    );
  }

  dispose() {
    this.eventController.abort();
    this.unmount();
    this.element.remove();
  }

  unmount() {
    this.resizeObserver?.disconnect();
    this.resizeObserver = undefined;
    this.unwatchBackground?.();
    this.unwatchBackground = undefined;
  }
}
