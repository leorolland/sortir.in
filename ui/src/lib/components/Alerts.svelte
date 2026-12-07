<script lang="ts" module>
  interface Alert {
    message: string;
    type: string;
    timeout?: number;
    html?: boolean;
  }

  let _alerts = $state<Alert[]>([]);
  export const alerts = {
    add({ message, type = "info", timeout = 0, html = false }: Alert) {
      const alert = { message, type, html };
      _alerts = _alerts.concat(alert);
      if (timeout) {
        setTimeout(() => {
          dismiss(alert);
        }, timeout);
      }
    },
    info(message: string, timeout = 0) {
      this.add({ message, type: "info", timeout });
    },
    success(message: string, timeout = 0) {
      this.add({ message, type: "success", timeout });
    },
    warning(message: string, timeout = 0) {
      this.add({ message, type: "warning", timeout });
    },
    error(message: string, timeout = 0) {
      this.add({ message, type: "error", timeout });
    },
  };

  // Reactive read of the alert list for templates: lets callers hide their
  // alert containers entirely (iOS 26 Safari samples transparent fixed
  // elements at the top edge to tint its chrome, painting an opaque bar
  // over the page — so an empty overlay must not exist in the render tree).
  export function hasAlerts(): boolean {
    return _alerts.length > 0;
  }

  function dismiss(alert: Alert) {
    _alerts = _alerts.filter((a) => a !== alert);
  }

  function dismissAll() {
    _alerts = [];
  }
  function onunhandledrejection(e: PromiseRejectionEvent) {
    alerts.error(e.reason.toString());
    const { data = {} } = (e.reason.response ?? {}) as {
      data?: Record<string, { message?: string }>;
    };
    for (const [key, value] of Object.entries(data)) {
      alerts.error(`${key}: ${value?.message}`);
    }
  }
</script>

<!-- to display alerts for unhandled promise rejections -->
<svelte:window {onunhandledrejection} />

<article>
  {#if _alerts.length > 1}
    <button onclick={dismissAll} class="small">&times; dismiss all</button>
  {/if}
  {#each _alerts as alert}
    <blockquote class={alert.type}>
      <button onclick={() => dismiss(alert)} class="dismiss small round">
        &times;
      </button>
      {#if alert.html}
        {@html alert.message}
      {:else}
        {alert.message}
      {/if}
    </blockquote>
  {/each}
</article>

<style lang="scss">
  .dismiss {
    cursor: pointer;
    padding: 10px 10px;
    border-radius: 50%;
    height: 1em;
    width: 1em;
    display: flex;
  }

  blockquote {
    margin: 0.5rem 0;
    background-color: var(--button-base);
    display: flex;
    gap: 1em;
    > * {
      flex: 0;
    }
  }
  .info {
    color: var(--color-info);
    border-left-color: var(--color-info);
  }
  .success {
    color: var(--color-success);
    border-left-color: var(--color-success);
  }
  .warning {
    color: var(--color-warning);
    border-left-color: var(--color-warning);
  }
  .error {
    color: var(--color-error);
    border-left-color: var(--color-error);
  }
</style>
