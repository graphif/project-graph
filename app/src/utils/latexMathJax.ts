import { liteAdaptor } from "mathjax-full/js/adaptors/liteAdaptor.js";
import { RegisterHTMLHandler } from "mathjax-full/js/handlers/html.js";
import { TeX } from "mathjax-full/js/input/tex.js";
import { AllPackages } from "mathjax-full/js/input/tex/AllPackages.js";
import { mathjax } from "mathjax-full/js/mathjax.js";
import { SVG } from "mathjax-full/js/output/svg.js";

const adaptor = liteAdaptor();
RegisterHTMLHandler(adaptor);

const enabledPackages = new Set([
  "base",
  "ams",
  "amscd",
  "boldsymbol",
  "braket",
  "bussproofs",
  "cancel",
  "cases",
  "centernot",
  "color",
  "empheq",
  "enclose",
  "gensymb",
  "mathtools",
  "mhchem",
  "newcommand",
  "textcomp",
  "textmacros",
  "upgreek",
]);

export function createMathJaxRenderer(preamble: string, requested: string[]) {
  const selected = new Set([...enabledPackages, ...requested]);
  const input = new TeX({
    packages: AllPackages.filter((name) => selected.has(name)),
    tags: "none",
    maxBuffer: 64 * 1024,
    formatError: (_input: unknown, error: { message: string }) => {
      throw new SyntaxError(error.message);
    },
  });
  const doc = mathjax.document("", { InputJax: input, OutputJax: new SVG({ fontCache: "none" }) });

  return (source: string, display: boolean): string => {
    input.reset();
    const expression = preamble ? `${preamble}\n${source}` : source;
    return adaptor.outerHTML(doc.convert(expression, { display }));
  };
}
