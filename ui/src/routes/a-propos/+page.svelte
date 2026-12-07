<script lang="ts">
  // The <title> is set in +page.ts's load (see the comment there).
</script>

<svelte:head>
  <meta
    name="description"
    content="Comment fonctionne sortir.in : agrégation d'événements publics en Europe, sources, mentions légales et hébergement."
  />
</svelte:head>

<div class="propos">
  <header class="head">
    <a class="logo" href="/" data-sveltekit-reload>
      <svg class="logo-mark" viewBox="0 0 512 512" aria-hidden="true">
        <rect width="512" height="512" fill="#e30613" />
        <path d="M0 96 L316 256 L0 416 Z" fill="#fff" />
      </svg>sortir<span class="logo-dot">.in</span>
    </a>
    <h1>Le projet, les données, le droit.</h1>
  </header>

  <section class="block">
    <p class="intro">
      sortir.in agrège les événements publics autour de vous — concerts, films,
      marchés, expositions, spectacles — et les pose sur une carte. Pas de
      compte, pas de fil : une affiche, un moment.
    </p>
  </section>

  <section class="block">
    <h2 class="section">Comment ça marche</h2>
    <ol class="steps">
      <li>
        <span class="step-num">01</span>
        <div class="step-body">
          <h3>Collecte</h3>
          <p>
            Deux fois par jour, huit sources publiques sont parcourues pour plus
            de cent villes européennes — de Paris à Londres et Genève —, des
            billetteries locales aux données ouvertes des collectivités.
          </p>
        </div>
      </li>
      <li>
        <span class="step-num">02</span>
        <div class="step-body">
          <h3>Validation</h3>
          <p>
            Chaque événement doit être daté, géolocalisé et à venir. Les
            tournées de plus de quinze jours et les doublons sont écartés.
          </p>
        </div>
      </li>
      <li>
        <span class="step-num">03</span>
        <div class="step-body">
          <h3>Publication</h3>
          <p>
            Les événements alimentent une API publique et s'affichent sur la
            carte par fenêtres — ce soir, demain, cette semaine — avec des
            coupures à 3&nbsp;h du matin, pour que la nuit appartienne au jour
            qui l'a commencée.
          </p>
        </div>
      </li>
      <li>
        <span class="step-num">04</span>
        <div class="step-body">
          <h3>Expiration</h3>
          <p>
            Un événement terminé disparaît de l'affiche en moins d'une minute.
          </p>
        </div>
      </li>
    </ol>
  </section>

  <section class="block">
    <h2 class="section">Les sources</h2>
    <ul class="sources">
      <li>
        <a href="https://bobine.art" target="_blank" rel="noopener noreferrer">
          La Bobine Culturelle
        </a><span>bobine.art</span>
      </li>
      <li>
        <a
          href="https://openagenda.com"
          target="_blank"
          rel="noopener noreferrer"
        >
          OpenAgenda
        </a><span>openagenda.com</span>
      </li>
      <li>
        <a href="https://www.jds.fr" target="_blank" rel="noopener noreferrer">
          JDS
        </a><span>jds.fr</span>
      </li>
      <li>
        <a
          href="https://allevents.in"
          target="_blank"
          rel="noopener noreferrer"
        >
          AllEvents
        </a><span>allevents.in</span>
      </li>
      <li>
        <a
          href="https://data.datatourisme.fr"
          target="_blank"
          rel="noopener noreferrer"
        >
          DATAtourisme
        </a><span>data.datatourisme.fr</span>
      </li>
      <li>
        <a
          href="https://opendata.paris.fr"
          target="_blank"
          rel="noopener noreferrer"
        >
          Que faire à Paris
        </a><span>opendata.paris.fr</span>
      </li>
      <li>
        <a
          href="https://www.marches-de-france.fr"
          target="_blank"
          rel="noopener noreferrer"
        >
          Marchés de France
        </a><span>marches-de-france.fr</span>
      </li>
      <li>
        <a
          href="https://infomaniak.events"
          target="_blank"
          rel="noopener noreferrer"
        >
          Infomaniak Events
        </a><span>infomaniak.events</span>
      </li>
    </ul>
    <p class="note">
      Les données d'événements restent la propriété de leurs producteurs
      respectifs ; elles sont réutilisées dans le cadre de leurs ouvertures
      publiques.
    </p>
  </section>

  <section class="block legal">
    <h2 class="section">Mentions légales</h2>
    <dl>
      <dt>Éditeur</dt>
      <dd>
        Site édité à titre non professionnel. En application de l'article 6,
        III, 2° de la LCEN, l'éditeur — personne physique — exerce son droit
        d'anonymat : son identité lui a été communiquée à l'hébergeur, qui est
        tenu au secret professionnel.
      </dd>
      <dt>Contact</dt>
      <dd>rolland.leo (arobase) orange.fr</dd>
      <dt>Directeur de la publication</dt>
      <dd>L'éditeur, dans les conditions décrites ci-dessus.</dd>
      <dt>Hébergement</dt>
      <dd>
        Infomaniak Network SA — rue Eugène-Marziano 25, 1227 Les Acacias,
        Genève, Suisse<br />
        +41 22 820 35 44 — www.infomaniak.com<br />
        Registre du commerce de Genève : CH-660.0.059.996-1 — IDE/TVA : CHE-103.167.648<br
        />
        L'hébergeur est soumis au droit suisse ; l'édition du site demeure régie par
        le droit français.
      </dd>
      <dt>Données personnelles</dt>
      <dd>
        Aucune donnée personnelle n'est collectée : pas de compte, pas de
        cookie, pas de mesure d'audience ni de traceur. Seules vos préférences
        d'affichage (filtres, vue de la carte) restent dans votre navigateur et
        ne sont jamais transmises. Pour toute demande relative à vos données,
        écrivez à l'adresse de contact ci-dessus.
      </dd>
      <dt>Propriété intellectuelle</dt>
      <dd>
        Le logiciel du site est open source (<a
          href="https://github.com/leorolland/sortir.in"
          target="_blank"
          rel="noopener noreferrer"
        >
          github.com/leorolland/sortir.in
        </a>). Les données d'événements appartiennent à leurs producteurs,
        listés ci-dessus ; le fond de carte s'appuie sur les données Natural
        Earth, domaine public.
      </dd>
      <dt>Droit applicable</dt>
      <dd>
        Droit français, notamment la loi n° 2004-575 du 21 juin 2004 pour la
        confiance dans l'économie numérique (LCEN).
      </dd>
    </dl>
  </section>

  <p class="back"><a href="/" data-sveltekit-reload>← retour à l'affiche</a></p>
</div>

<style>
  .propos {
    max-width: 680px;
    margin: 0 auto;
    padding: 48px 24px 80px;
    background: #fff;
    color: #111;
  }

  /* Masthead: the brand mark carries the 5px rule and links home — the
     landing's own wordmark treatment, scaled under the page title */
  .head {
    margin-bottom: 28px;
  }

  .logo {
    display: block;
    border-top: 5px solid #111;
    padding-top: 14px;
    margin: 0 0 18px;
    font-size: clamp(1.7rem, 4vw, 2.2rem);
    font-weight: 800;
    letter-spacing: -0.03em;
    line-height: 1;
    color: #111;
    text-decoration: none;
  }

  .logo-mark {
    width: 0.55em;
    height: 0.55em;
    margin-right: 0.14em;
  }

  .logo-dot {
    color: #e30613;
    font-weight: 500;
  }

  .logo:hover {
    color: #e30613;
  }

  h1 {
    margin: 0;
    font-size: clamp(34px, 8vw, 56px);
    font-weight: 900;
    letter-spacing: -0.03em;
    line-height: 0.95;
  }

  .block {
    margin-top: 44px;
  }

  .intro {
    margin: 0;
    font-size: 17px;
    line-height: 1.6;
  }

  .section {
    display: flex;
    align-items: baseline;
    border-top: 3px solid #111;
    padding-top: 10px;
    margin: 0 0 20px;
    font-size: 11px;
    font-weight: 900;
    letter-spacing: 0.22em;
    text-transform: uppercase;
  }

  /* ————— steps ————— */

  .steps {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 22px;
  }

  .steps li {
    display: grid;
    grid-template-columns: 52px 1fr;
    gap: 16px;
    align-items: start;
  }

  .step-num {
    font-size: 30px;
    font-weight: 900;
    letter-spacing: -0.03em;
    line-height: 1;
    color: #e30613;
    font-variant-numeric: tabular-nums;
  }

  .step-body h3 {
    margin: 0 0 4px;
    font-size: 14px;
    font-weight: 900;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }

  .step-body p {
    margin: 0;
    font-size: 15px;
    line-height: 1.6;
  }

  /* ————— sources ————— */

  .sources {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .sources li {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 12px;
    padding: 9px 0;
    border-bottom: 1px solid #e6e6e6;
  }

  .sources a {
    font-size: 14px;
    font-weight: 700;
    color: #111;
    text-decoration: none;
  }

  .sources a:hover {
    color: #e30613;
    text-decoration: underline;
    text-underline-offset: 3px;
  }

  .sources span {
    font-size: 12px;
    color: #777;
    font-variant-numeric: tabular-nums;
  }

  .note {
    margin: 14px 0 0;
    font-size: 12px;
    line-height: 1.6;
    color: #777;
  }

  /* ————— mentions légales ————— */

  .legal dl {
    margin: 0;
  }

  .legal dt {
    margin-top: 18px;
    font-size: 11px;
    font-weight: 900;
    letter-spacing: 0.18em;
    text-transform: uppercase;
    color: #777;
  }

  .legal dd {
    margin: 6px 0 0;
    font-size: 14px;
    line-height: 1.65;
  }

  .legal a {
    color: #111;
    text-decoration: underline;
    text-decoration-color: #e30613;
    text-underline-offset: 3px;
  }

  .legal a:hover {
    color: #e30613;
  }

  .back {
    margin: 48px 0 0;
    border-top: 3px solid #111;
    padding-top: 14px;
  }

  .back a {
    font-size: 12px;
    font-weight: 900;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: #111;
    text-decoration: none;
  }

  .back a:hover {
    color: #e30613;
  }
</style>
