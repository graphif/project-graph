// @vitest-environment jsdom

import { expect, it, vi } from "vitest";
import { renderLatexPreview, renderLatexSvgImage, type LatexRenderOptions } from "./latexRendering";

const options: LatexRenderOptions = {
  source: String.raw`轨迹 $\vec{r}=\vec{r}(t)$`,
  kind: "text",
  preamble: "",
  fontFamily: "sans-serif",
  fontSize: 32,
  color: "#222222",
};

it("reports an unsupported vardelta without starting XeLaTeX and respects a user macro", async () => {
  const source = String.raw`光程差为$$\vardelta=\frac{d}{D}x+\frac{lambda}{2}$$`;
  await expect(renderLatexPreview({ ...options, source })).rejects.toThrow("vardelta");
  const preview = await renderLatexPreview({
    ...options,
    source,
    preamble: String.raw`\newcommand{\vardelta}{\delta}`,
  });
  expect(preview.querySelector("svg path")).not.toBeNull();
});

it.each([
  {
    source: [
      "切向加速度",
      String.raw`$\left|\vec{a}_t\right|=\frac{d\left|\vec{v}\right|}{dt}=R\alpha,\alpha$为角加速度`,
      String.raw`$\vec{a}_t$ 的方向：沿着圆周的切向`,
    ].join("\n"),
    text: "为角加速度",
    displayBlocks: 0,
  },
  {
    source: String.raw`$$m\vec a=m \vec a' + m \vec{a_0}$$代入$$F=m \vec a$$得到$$F-m \vec{a_0}=m \vec a'$$其中$-m \vec{a_0}$称之为惯性力`,
    text: "称之为惯性力",
    displayBlocks: 3,
  },
])("keeps formula paths and $text in the self-contained SVG", async ({ source, text, displayBlocks }) => {
  const fonts = Object.getOwnPropertyDescriptor(document, "fonts");
  Object.defineProperty(document, "fonts", { configurable: true, value: { ready: Promise.resolve() } });
  const formulaBox = vi
    .spyOn(SVGElement.prototype, "getBoundingClientRect")
    .mockReturnValue(new DOMRect(0, 0, 301.25, 56.5));
  vi.stubGlobal(
    "Image",
    class {
      src = "";
      width = 320;
      height = 320;
      decode() {
        return Promise.resolve();
      }
    },
  );
  try {
    const controller = new AbortController();
    const abandoned = renderLatexSvgImage({ ...options, source }, controller.signal);
    const shared = Promise.all([
      renderLatexSvgImage({ ...options, source }),
      renderLatexSvgImage({ ...options, source }),
    ]);
    controller.abort();
    await expect(abandoned).rejects.toMatchObject({ name: "AbortError" });
    const [image, duplicate] = await shared;
    expect(duplicate).toBe(image);
    const uriPrefix = "data:image/svg+xml;charset=utf-8,";
    expect(image.src.startsWith(uriPrefix)).toBe(true);
    const markup = decodeURIComponent(image.src.slice(uriPrefix.length));
    const svg = new DOMParser().parseFromString(markup, "image/svg+xml");
    const formula = svg.querySelector("foreignObject mjx-container > svg");
    expect(formula?.getAttribute("width")).toBe("301.25");
    expect(formula?.getAttribute("height")).toBe("56.5");
    expect(formula?.querySelector("path")).not.toBeNull();
    expect(svg.querySelector("foreignObject")?.textContent).toContain(text);
    expect(svg.querySelector("foreignObject style")?.textContent).toContain("mjx-container > svg { display: block; }");
    expect(svg.querySelectorAll('mjx-container[display="true"]')).toHaveLength(displayBlocks);
    expect(svg.querySelector("image")).toBeNull();
  } finally {
    formulaBox.mockRestore();
    vi.unstubAllGlobals();
    if (fonts) Object.defineProperty(document, "fonts", fonts);
    else Reflect.deleteProperty(document, "fonts");
  }
});

it("uses the same SVG math with a shared preamble in successive live previews", async () => {
  const preamble = String.raw`\newcommand{\vpos}{\vec{r}}`;
  for (const source of [String.raw`$\vpos$`, String.raw`$\vpos(t)$`]) {
    const output = await renderLatexPreview({ ...options, source, preamble });
    expect(output.querySelector("mjx-container svg path")).not.toBeNull();
  }
});

it("preserves inline formula colors in the SVG preview", async () => {
  const output = await renderLatexPreview({ ...options, source: String.raw`$\textcolor{red}{r}$` });
  expect(output.querySelector('svg [fill="red"] path')).not.toBeNull();
});
