// Store for metadata
import { writable } from "svelte/store";

// Create a writable store for metadata
export const metadata = writable({
  title: "sortir.in — Trouvez ce qui se passe autour de vous",
  headline: "Sortir.in - Trouvez les événements près de chez vous",
  description: "Sortir.in - Trouvez les événements près de chez vous",
});
