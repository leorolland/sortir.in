// Prerendered as a client-only shell (ssr stays false, inherited from
// +layout.ts): the empty build/map/index.html is what PocketBase serves for
// /map/ deep links. Without it the server would fall back to the prerendered
// landing page instead of booting the map.
export const prerender = true;
