<script lang="ts">
  // Legacy map chrome (pre-swiss theme): renders the old sidebar and date
  // selector exactly as MapView did. Keeping them behind this component lets
  // the theme lazy-load them — and their scoped styles — only when the
  // legacy theme is active.
  import MapSidebar from '$lib/components/MapSidebar.svelte';
  import DateRangeSelector from '$lib/components/DateRangeSelector.svelte';
  import type { EventsResponse } from '$lib/pocketbase/generated-types';
  import { writable } from 'svelte/store';
  import { DateRange } from '$lib/utils/dateUtils';

  let { collapsed, onEventClick, dateRange, day, onPickRange, onPickDay }: {
    collapsed: boolean;
    onEventClick: (event: EventsResponse) => void;
    dateRange: DateRange;
    day: Date | null;
    onPickRange: (range: DateRange) => void;
    onPickDay: (day: Date | null) => void;
  } = $props();

  // DateRangeSelector takes the selected range as a writable store: bridge
  // the rune prop into the store so both stay in sync (the effect sets the
  // initial value too — the constructor argument would only capture it)
  const rangeStore = writable<DateRange>(DateRange.TODAY);
  $effect(() => {
    rangeStore.set(dateRange);
  });
</script>

<MapSidebar collapsed={collapsed} onEventClick={onEventClick} />

<DateRangeSelector
  selectedDateRange={rangeStore}
  selectedDay={day}
  onPickRange={onPickRange}
  onClearDay={() => onPickDay(null)}
/>
