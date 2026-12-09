// Raw emoji markers for permanent places (ADR 0016): no paper circle, no
// glyph design — just the system emoji, drawn to a canvas so MapLibre can
// register it as an image. Canvas work must stay off module level: the
// renderer is called client-side only (SSR has no document).
export const PLACE_MARKER_SIZE = 22;

// Same 2x rendering as the event pins (map.addImage pixelRatio).
export const PLACE_PIXEL_RATIO = 2;

const EMOJI_FONT =
  '"Apple Color Emoji", "Noto Color Emoji", "Segoe UI Emoji", sans-serif';

export function createPlacePinEmoji(emoji: string): string {
  const size = PLACE_MARKER_SIZE * PLACE_PIXEL_RATIO;
  const canvas = document.createElement("canvas");
  canvas.width = size;
  canvas.height = size;
  const ctx = canvas.getContext("2d");
  if (!ctx) return "";

  ctx.font = `${Math.floor(size * 0.72)}px ${EMOJI_FONT}`;
  ctx.textAlign = "center";
  ctx.textBaseline = "middle";
  ctx.fillText(emoji, size / 2, size / 2 + 1);
  return canvas.toDataURL("image/png");
}

// One emoji per PlaceKind; unknown kinds fall back to the pin.
const PLACE_EMOJIS: Record<string, string> = {
  default: "📍",
  museum: "🗿",
  culture: "🏛️",
  leisure: "📍",
  nature: "🌳",
  heritage: "⛪",
};

export function placeEmojiFor(kind: string): string {
  return PLACE_EMOJIS[kind] ?? PLACE_EMOJIS.default;
}

export function placeEmojis(): [string, string][] {
  return Object.entries(PLACE_EMOJIS);
}
