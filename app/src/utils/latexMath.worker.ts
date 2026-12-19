import { createMathJaxRenderer } from "./latexMathJax";

let renderer: ReturnType<typeof createMathJaxRenderer> | undefined;
let lastPreamble = "";

self.onmessage = ({ data }) => {
  try {
    if (!renderer || lastPreamble !== data.preamble) {
      renderer = createMathJaxRenderer(data.macros, data.packages);
      lastPreamble = data.preamble;
    }
    const output = data.formulas.map(([source, display]: [string, boolean]) => renderer!(source, display));
    self.postMessage({ output });
  } catch (error) {
    self.postMessage({ error: String(error instanceof Error ? error.message : error) });
  }
};
