<script lang="ts">
  import { page } from "$app/state";
</script>

<pre>{page.status} - {page.error?.message}</pre>
