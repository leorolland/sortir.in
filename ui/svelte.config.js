import adapter from "@sveltejs/adapter-static";
import preprocess from "svelte-preprocess";

/** @type {import('@sveltejs/kit').Config} */
const config = {
  // Consult https://github.com/sveltejs/svelte-preprocess
  // for more information about preprocessors
  preprocess: preprocess(),

  kit: {
    alias: {
      $lib: "src/lib",
    },
    // Crawl starts at / (the landing); prerenderable routes linked from it
    // (the map shell) are discovered from there. /stats/ and /a-propos/
    // render their links client-side (folded menu), so both are seeded as
    // explicit entries
    prerender: {
      entries: ["/", "/stats/", "/a-propos/"],
      // /villes/ is rendered by the Go binary, not by SvelteKit: the
      // prerender crawler hits a 404 on it by design (ADR 0013) — ignore
      // it, fail the build on anything else
      handleHttpError: ({ path, message }) => {
        if (path === "/villes/") return;
        throw new Error(message);
      },
    },
    adapter: adapter({
      // The landing / is prerendered to build/index.html, and adapter-static
      // writes the fallback after prerendered pages — a fallback named
      // index.html would overwrite it, so the SPA shell lives in spa.html
      fallback: "spa.html",
    }),
  },
};

export default config;
