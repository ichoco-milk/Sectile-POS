<script lang="ts">
  import type { LogEntry } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { formatDetails } from './format'

  let { entry }: { entry: LogEntry } = $props()

  const timeFormat = $derived(new Intl.DateTimeFormat(i18n.language, { dateStyle: 'short', timeStyle: 'medium' }))
</script>

<li class="grid gap-x-4 gap-y-1 px-4 py-2 sm:grid-cols-[9.5rem_4rem_5rem_1fr]">
  <time class="text-ink-muted tabular-nums" datetime={entry.time}>
    {entry.time && timeFormat.format(new Date(entry.time))}
  </time>
  <span class={entry.level === 'ERROR' ? 'font-bold text-danger' : 'text-ink-muted'}>{entry.level}</span>
  <span class="text-ink-muted">{i18n.t.logs.sources[entry.source]}</span>
  <div class="min-w-0 wrap-anywhere">
    <p class="font-semibold">{entry.message}</p>
    <p class="font-mono text-xs whitespace-pre-wrap text-ink-muted">{formatDetails(entry)}</p>
  </div>
</li>
