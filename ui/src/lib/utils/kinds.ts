export const KIND_LABELS: Record<string, string> = {
  concert: 'Concerts',
  movie: 'Film',
  theater: 'Théâtre',
  festival: 'Festivals',
  party: 'Soirées',
  karaoke: 'Karaoké',
  business: 'Professionnel',
  'food-drinks': 'Food & boissons',
  sports: 'Sports',
  exhibitions: 'Expositions',
  'health-wellness': 'Bien-être',
  circus: 'Cirque',
  workshop: 'Ateliers',
  'flea-market': 'Brocantes',
  market: 'Marchés',
  solidarity: 'Solidarité'
};

export function kindLabel(kind: string): string {
  return KIND_LABELS[kind] ?? kind.charAt(0).toUpperCase() + kind.slice(1);
}

/**
 * Singular phrases with their article, used by the landing sentence
 * ("Je veux sortir voir un concert…"). Defaults to the plural label
 * lowercased when a kind has no phrase.
 */
export const KIND_PHRASES: Record<string, string> = {
  concert: 'un concert',
  movie: 'un film',
  theater: 'une pièce de théâtre',
  festival: 'un festival',
  party: 'une soirée',
  karaoke: 'un karaoké',
  exhibitions: 'une exposition',
  circus: 'un cirque',
  sports: 'un match',
  'health-wellness': 'une séance bien-être',
  workshop: 'un atelier',
  market: 'un marché',
  'flea-market': 'une brocante',
  'food-drinks': 'une dégustation',
  business: 'un événement pro',
  solidarity: 'une action solidaire'
};

export function kindPhrase(kind: string): string {
  return KIND_PHRASES[kind] ?? kindLabel(kind).toLowerCase();
}
