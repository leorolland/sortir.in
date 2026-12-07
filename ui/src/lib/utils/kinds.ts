export const KIND_LABELS: Record<string, string> = {
  concert: "Concerts",
  movie: "Film",
  theater: "Théâtre",
  festival: "Festivals",
  party: "Soirées",
  karaoke: "Karaoké",
  business: "Professionnel",
  "food-drinks": "Food & boissons",
  sports: "Sports",
  exhibitions: "Expositions",
  "health-wellness": "Bien-être",
  circus: "Cirque",
  workshop: "Ateliers",
  "flea-market": "Brocantes",
  market: "Marchés",
  solidarity: "Solidarité",
};

export function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind.charAt(0).toUpperCase() + kind.slice(1);
}

// Parses a `quoi` URL value (ADR 0011) into a kind list: `tout`/empty means
// every kind, a category id expands to its kinds, anything else is a
// comma-separated kind list. null = no kind pick (the default: every kind).
export function parseKindsParam(
  param: string | null,
  categories: { id: string; kinds: string[] }[]
): string[] | null {
  if (param === null) return null;
  if (param === "tout" || param === "") return [];
  const category = categories.find((candidate) => candidate.id === param);
  if (category) return [...category.kinds];
  const kinds = param.split(",").filter((kind) => kind in KIND_LABELS);
  return kinds.length > 0 ? kinds : null;
}

/**
 * Singular phrases with their article, used by the landing sentence
 * ("Je veux sortir voir un concert…"). Defaults to the plural label
 * lowercased when a kind has no phrase.
 */
export const KIND_PHRASES: Record<string, string> = {
  concert: "un concert",
  movie: "un film",
  theater: "une pièce de théâtre",
  festival: "un festival",
  party: "une soirée",
  karaoke: "un karaoké",
  exhibitions: "une exposition",
  circus: "un cirque",
  sports: "un match",
  "health-wellness": "une séance bien-être",
  workshop: "un atelier",
  market: "un marché",
  "flea-market": "une brocante",
  "food-drinks": "une dégustation",
  business: "un événement pro",
  solidarity: "une action solidaire",
};

export function kindPhrase(kind: string): string {
  return KIND_PHRASES[kind] ?? kindLabel(kind).toLowerCase();
}
