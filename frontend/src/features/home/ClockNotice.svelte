<script lang="ts">
  import { dayBefore, formatDay } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'

  /** Nobody had the app before. When the battery of a PC runs out, its clock starts again some years ago. */
  const FIRST_DAY = '2026-12-25'

  const today = dayBefore(0)
</script>

{#if today < FIRST_DAY}
  <p class="rounded-xl bg-surface px-4 py-3 font-semibold text-danger shadow-card">
    {i18n.t.home.wrongDate(formatDay(today))}
  </p>
{/if}
