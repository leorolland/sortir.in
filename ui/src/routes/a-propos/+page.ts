import type { PageLoad } from "./$types";

// Same overrides as the landing: this page carries the legal notices, so it
// must exist as plain crawlable HTML, without JavaScript. The title returns
// as load data — +layout.svelte reads it from $page.data, which gives the
// prerendered HTML a single, correct <title> with no head duplication.
export const ssr = true;
export const prerender = true;

export const load: PageLoad = () => {
  return { title: "À propos — le projet et les mentions légales" };
};
