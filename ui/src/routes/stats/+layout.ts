// Prerendered as a client-only shell (ssr stays false, inherited from the
// root +layout.ts): the empty build/stats/index.html is what PocketBase
// serves for /stats deep links — same pattern as /map/.
export const prerender = true;
