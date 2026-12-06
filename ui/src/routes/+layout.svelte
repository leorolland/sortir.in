<script lang="ts">
  import "../app.scss";
  import { base } from "$app/paths";
  import { page } from "$app/stores";
  import Alerts, { hasAlerts } from "$lib/components/Alerts.svelte";
  import InstallPrompt from "$lib/components/InstallPrompt.svelte";
  import { metadata } from "$lib/metadata";
  const { data, children } = $props();
  const config = $derived(data.config ?? {});
  // a page load can override the layout title with a `title` key (a-propos)
  const pageTitle = $derived($page.data.title ?? $metadata.title);

  $effect(() => {
    if ($page.error) {
      $metadata.title = $page.error.message;
    }
  });
</script>

<svelte:head>
  <title>{pageTitle}{config.site?.name ? ` | ${config.site.name}` : ''}</title>
</svelte:head>

<!-- Rendered only when alerts exist: a transparent fixed overlay at the top
     edge makes iOS 26 Safari paint its chrome opaque, hiding the map. -->
{#if hasAlerts()}
  <div class="alerts-container">
    <Alerts />
  </div>
{/if}
<main class="fullscreen">
  {@render children()}
</main>
<!-- Self-gating: iOS Safari only, never in standalone -->
<InstallPrompt />

<style lang="scss">

  .alerts-container {
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    z-index: 900;
    padding: env(safe-area-inset-top) 1rem 0;
  }

  main.fullscreen {
    flex-grow: 1;
    height: 100%;
    width: 100%;
  }
</style>
