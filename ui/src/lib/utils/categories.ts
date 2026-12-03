export type Category = {
  id: string;
  name: string;
  emoji: string;
  // Short French hint of the filters the button will activate
  summary: string;
  kinds: string[];
};

// Landing page categories: each button activates the union of its kind
// filters on the map (ADR 0009). Must stay in sync with the kinds produced
// by the collectors (pkg/application/kinds.go).
export const CATEGORIES: Category[] = [
  {
    id: "arts",
    name: "Arts/Événementiel",
    emoji: "🎨",
    summary: "Musique, cinéma, théâtre…",
    kinds: [
      "concert",
      "theater",
      "movie",
      "festival",
      "party",
      "karaoke",
      "exhibitions",
      "circus",
    ],
  },
  {
    id: "physique",
    name: "Santé/Nature",
    emoji: "🏃",
    summary: "Sports, nature, bien-être…",
    kinds: ["sports", "health-wellness", "workshop"],
  },
  {
    id: "commerce",
    name: "Commerce",
    emoji: "🛍️",
    summary: "Marchés, brocantes, dégustations…",
    kinds: ["market", "flea-market", "food-drinks"],
  },
  {
    id: "developpement",
    name: "Développement",
    emoji: "🤝",
    summary: "Rencontres, salons, meetups…",
    kinds: ["business", "solidarity"],
  },
];
