import { describe, expect, it } from "vitest";
import katex from "katex";
import { extractLatexSource } from "./latex";
import { buildLatexDocument, hasLatexContent } from "./latexRendering";

describe("whole-node LaTeX detection", () => {
  it.each(["$x^2$", "$$x^2$$", "\\[x^2\\]", "\\(x^2\\)"])("recognizes %s", (source) => {
    expect(extractLatexSource(source)).toBe("x^2");
  });
  it.each([
    "",
    "$$",
    "$$$$",
    "$ $",
    "$a$ and $b$",
    "价格 $20",
    "说明 \\begin{equation}x\\end{equation}",
    "\\begin{equation}x\\end{align}",
  ])("keeps non-formulas as text: %s", (source) => {
    expect(extractLatexSource(source)).toBeNull();
  });
  it("recognizes and renders the equation from test.prg with Chinese text", () => {
    const source = String.raw`\begin{equation}
    \mathbf{F} = \frac{d\mathbf{p}}{dt}, \quad \text{其中 } \mathbf{p} = m\mathbf{v}
\end{equation}`;
    expect(extractLatexSource(source)).toBe(source);
    const html = katex.renderToString(source, { throwOnError: true, displayMode: true });
    expect(html).toContain('class="katex"');
    expect(html).not.toContain('class="katex-error"');
    expect(html).toContain("其中");
  });
});

describe("LaTeX text nodes", () => {
  it.each(["普通中文笔记", String.raw`成本 \$100`, String.raw`C:\Users\notes`])(
    "keeps ordinary content as text: %s",
    (source) => {
      expect(hasLatexContent(source)).toBe(false);
    },
  );

  it("keeps prose line breaks and compiles tagged environments as display math", () => {
    const source = [
      String.raw`由条件 $u(0,t)=0$，可得：`,
      String.raw`\begin{align*}X(0)T(t)&=0\\X(l)T(t)&=0\end{align*}`,
      "误差小于 5%。",
    ].join("\n");
    const preamble = String.raw`\usepackage{mathtools}`;
    const document = buildLatexDocument({
      source,
      kind: "text",
      preamble,
      fontSize: 32,
      fontFamily: "system-ui",
      color: "#000000",
    });
    expect(hasLatexContent(source)).toBe(true);
    expect(document).toContain(preamble + "\n\\begin{document}");
    expect(document).toContain(String.raw`由条件 \(u(0,t)=0\)，可得：\par`);
    expect(document).toContain(String.raw`\begin{align*}X(0)T(t)&=0\\X(l)T(t)&=0\end{align*}`);
    expect(document).toContain(String.raw`误差小于 5\%。`);
  });

  it("keeps line breaks outside braced text commands when using a full package", () => {
    const document = buildLatexDocument({
      source: "先看能量。\n\\textcolor{blue}{守恒\n条件}",
      kind: "text",
      preamble: "\\usepackage{xcolor}",
      fontSize: 32,
      fontFamily: "system-ui",
      color: "#000000",
    });
    expect(document).toContain("先看能量。\n\\par\n\\textcolor{blue}{守恒\n条件}");
  });
});
