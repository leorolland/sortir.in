import { browser } from "$app/environment";
import { redirect } from "@sveltejs/kit";
import type { PageLoad } from "./$types";

// Query parameters that identify a legacy map URL (ADR 0005 links shared
// before the landing page existed): redirect them to the moved map route.
const MAP_VIEW_PARAMS = ["lat", "lng", "z", "range", "pin"];

// The landing is the SEO surface: prerendered to real HTML for crawlers.
// Page-level overrides of the global SPA mode set in +layout.ts.
export const ssr = true;
export const prerender = true;

export const load: PageLoad = ({ url }) => {
  // Query strings don't exist on a prerendered page; the redirect only
  // applies to live visits of /?lat=... (loads re-run in the browser).
  if (!browser) return;
  if (MAP_VIEW_PARAMS.some((p) => url.searchParams.has(p))) {
    redirect(307, `/map/${url.search}`);
  }
};
