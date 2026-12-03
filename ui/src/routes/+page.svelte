<script lang="ts">
  import { metadata } from "$lib/metadata.js";
  import Landing from "$lib/components/landing/Landing.svelte";

  $effect(() => {
    $metadata.title = "Que se passe-t-il près de vous ?";
    $metadata.headline = "";
  });
</script>

<Landing />
