/**
 * Short place label for tight spots — a faithful port of
 * pkg/application/place_title.go (ShortPlaceTitle), the same tool that
 * renders the small pin labels on the map. Keep the two in sync.
 *
 * Dash-only separators are ignored ("Espace 1789 - Salle 2") and stray
 * dashes or spaces at the edges are trimmed.
 *
 * "Cinéma Saint-André des Prés" → "Saint-André", "13 Rue Henri" → ""
 */
const VENUE_TYPE_WORDS = new Set([
  "arena",
  "arenes",
  "bar",
  "basilique",
  "bibliotheque",
  "boulangerie",
  "brasserie",
  "cafe",
  "cathedrale",
  "chateau",
  "cinema",
  "cirque",
  "eglise",
  "espace",
  "galerie",
  "gare",
  "halle",
  "halles",
  "hotel",
  "hyper",
  "hypermarket",
  "librairie",
  "maison",
  "mairie",
  "marche",
  "mediatheque",
  "museum",
  "musee",
  "parc",
  "pharmacie",
  "patisserie",
  "piscine",
  "restaurant",
  "salle",
  "stade",
  "supermarche",
  "supermarket",
  "synagogue",
  "temple",
  "theatre",
  "zoo",
]);

const TRAILING_STOP_WORDS = new Set([
  "a",
  "au",
  "aux",
  "d",
  "de",
  "des",
  "du",
  "en",
  "et",
  "la",
  "le",
  "les",
  "l",
  "of",
  "ou",
  "sur",
  "sous",
  "the",
]);

const STREET_WORDS = new Set([
  "allee",
  "avenue",
  "bd",
  "boulevard",
  "chemin",
  "impasse",
  "route",
  "rue",
  "voie",
  "zone",
]);

const GENERIC_WORDS = new Set([
  "cour",
  "cours",
  "esplanade",
  "parvis",
  "place",
  "square",
]);

function foldWord(word: string): string {
  return word.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "");
}

function isVenueTypeWord(word: string): boolean {
  return VENUE_TYPE_WORDS.has(foldWord(word));
}

function isTrailingStopWord(word: string): boolean {
  return TRAILING_STOP_WORDS.has(foldWord(word));
}

function isGenericPlaceWord(word: string): boolean {
  return GENERIC_WORDS.has(foldWord(word));
}

function isAddressLikePlace(words: string[]): boolean {
  if (words.length === 0) return false;
  if (/^\d/.test(words[0])) return true;
  return STREET_WORDS.has(foldWord(words[0]));
}

function titleCaseWord(word: string): string {
  const runes = [...word];
  let capitalize = true;
  for (let i = 0; i < runes.length; i++) {
    if (capitalize && /\p{L}/u.test(runes[i])) {
      runes[i] = runes[i].toUpperCase();
      capitalize = false;
    } else if (runes[i] === "-" || runes[i] === "'") {
      capitalize = true;
    }
  }
  return runes.join("");
}

function titleCaseWords(words: string[]): string {
  return words
    .map((word, i) =>
      i > 0 && isTrailingStopWord(word)
        ? word.toLowerCase()
        : titleCaseWord(word)
    )
    .join(" ");
}

export function shortPlaceTitle(place: string): string {
  const words = place.split(/\s+/).filter((word) => /[\p{L}\p{N}]/u.test(word));
  if (words.length === 0) return "";
  if (isAddressLikePlace(words)) return "";

  let i = 0;
  while (i < words.length && isVenueTypeWord(words[i])) i++;
  let core = words.slice(i);
  if (core.length === 0) core = words;
  const full = core;

  for (let j = core.length - 1; j >= 0; j--) {
    if (isTrailingStopWord(core[j])) {
      core = core.slice(0, j);
      break;
    }
  }

  if (
    core.length === 1 &&
    (isVenueTypeWord(core[0]) || isGenericPlaceWord(core[0]))
  ) {
    core = full;
  }

  if (core.length > 3) core = core.slice(0, 3);
  while (core.length > 0 && isTrailingStopWord(core[core.length - 1])) {
    core = core.slice(0, -1);
  }
  if (core.length === 0) {
    core = full.length > 3 ? full.slice(0, 3) : full;
  }

  if (core.length === 1 && isGenericPlaceWord(core[0])) return "";

  while (core.length > 1 && [...core.join(" ")].length > 24) {
    core = core.slice(0, -1);
  }
  let label = titleCaseWords(core);
  const runes = [...label];
  if (runes.length > 24) {
    label =
      runes
        .slice(0, 21)
        .join("")
        .replace(/[- ]+$/, "") + "…";
  }
  label = label.replace(/^[\s\-\u2013\u2014]+|[\s\-\u2013\u2014]+$/g, "");
  if (!label) return "";

  return label;
}
