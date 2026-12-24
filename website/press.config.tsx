import { getCollection } from "astro:content";
import { toFumadocsSource } from "@fumadocs/astro/source";
import { createPress } from "@fumapress/astro/config";

export default createPress(
  toFumadocsSource(await getCollection("docs"), await getCollection("meta"), {
    baseDir: "docs",
  }),
).config({
  site: { name: "Project Graph" },
  ui: {
    renderPage(props) {
      return props.renderDefault({ layout: "spacious" });
    },
  },
});
