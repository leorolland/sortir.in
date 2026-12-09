import { createDefaultPinSVG } from "./DefaultPinSVG";
import { createMoviePinSVG } from "./MoviePinSVG";
import { createTheaterPinSVG } from "./TheaterPinSVG";
import { createConcertPinSVG } from "./ConcertPinSVG";
import { createFestivalPinSVG } from "./FestivalPinSVG";
import { createPartyPinSVG } from "./PartyPinSVG";
import { createMarketPinSVG } from "./MarketPinSVG";
import { PIN_PIXEL_RATIO } from "./PinShape";
import { PLACE_PIXEL_RATIO } from "./PlacePinEmoji";

// Modern flat palette (Apple system colors), all high-contrast with white glyphs
const PIN_COLORS = {
  default: "#3A3A3C",
  movie: "#FF9500",
  concert: "#FF2D55",
  festival: "#BF5AF2",
  theater: "#5E5CE6",
  party: "#0A84FF",
  market: "#34C759",
};

// Génère tous les pins SVG avec leurs couleurs respectives
export const pinSVGs = {
  default: createDefaultPinSVG(PIN_COLORS.default),
  movie: createMoviePinSVG(PIN_COLORS.movie),
  concert: createConcertPinSVG(PIN_COLORS.concert),
  festival: createFestivalPinSVG(PIN_COLORS.festival),
  theater: createTheaterPinSVG(PIN_COLORS.theater),
  party: createPartyPinSVG(PIN_COLORS.party),
  market: createMarketPinSVG(PIN_COLORS.market),
};

// Raw emoji markers for permanent places (PlacePinEmoji.ts): registered as
// `place-<name>` images, rendered under the event pins.
export { createPlacePinEmoji, placeEmojis } from "./PlacePinEmoji";

// Exporte les fonctions de création pour une utilisation personnalisée
export {
  createDefaultPinSVG,
  createMoviePinSVG,
  createTheaterPinSVG,
  createConcertPinSVG,
  createFestivalPinSVG,
  createPartyPinSVG,
  createMarketPinSVG,
};

// Exporte les couleurs pour une utilisation externe
export { PIN_COLORS, PIN_PIXEL_RATIO, PLACE_PIXEL_RATIO };
