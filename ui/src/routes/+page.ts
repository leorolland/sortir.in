import { redirect } from "@sveltejs/kit";
import type { PageLoad } from "./$types";

// Query parameters that identify a legacy map URL (ADR 0005 links shared
// before the landing page existed): redirect them to the moved map route.
const MAP_VIEW_PARAMS = ["lat", "lng", "z", "range", "pin"];

export const load: PageLoad = ({ url }) => {
  if (MAP_VIEW_PARAMS.some((p) => url.searchParams.has(p))) {
    redirect(307, `/map/${url.search}`);
  }
};
