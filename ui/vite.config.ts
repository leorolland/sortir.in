import { sveltekit } from "@sveltejs/kit/vite";
import adapter from "@sveltejs/adapter-static";
import preprocess from "svelte-preprocess";
import type { UserConfig } from "vite";
import fs from "fs";

// detect if we're running inside docker and set the backend accordingly
const pocketbase_url = fs.existsSync("/.dockerenv")
  ? "http://pb:8090" // docker-to-docker
  : "http://127.0.0.1:8090"; // localhost-to-localhost

const config: UserConfig = {
  plugins: [
    sveltekit({
      preprocess: preprocess(),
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
    }),
  ],
  server: {
    allowedHosts: true,
    proxy: {
      // proxy "/api" and "/_/" (pocketbase dashboard) to pocketbase_url.
      // "/_" would also catch "/_app/*", which sveltekit serves itself in
      // dev (the hydration-time /_app/env.js module) and must not be
      // proxied away
      "/api": pocketbase_url,
      "/_/": pocketbase_url,
    },
  },
};

export default config;
