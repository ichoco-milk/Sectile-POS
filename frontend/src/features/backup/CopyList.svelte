<script lang="ts">
  import type { BackupCopy } from '$contract'
  import { formatMoment } from '$shared/dates'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { formatSize } from './format'

  type Props = {
    copies: BackupCopy[]
    onchoose: (copy: BackupCopy) => void
  }

  let { copies, onchoose }: Props = $props()

  const t = $derived(i18n.t.backup)
</script>

{#if copies.length === 0}
  <p class="text-ink-muted">{t.noCopies}</p>
{:else}
  <ul class="flex flex-col gap-2">
    {#each copies as copy (copy.name)}
      <li>
        <button
          type="button"
          onclick={() => onchoose(copy)}
          class="flex w-full items-center gap-4 rounded-xl bg-surface px-4 py-3 text-left shadow-card outline-none hover:ring-2 hover:ring-line focus:ring-4 focus:ring-focus"
        >
          <span class="font-semibold tabular-nums">{formatMoment(copy.madeAt)}</span>
          <span class="min-w-0 flex-1 truncate text-ink-muted">{copy.pc}</span>
          <span class="text-ink-muted tabular-nums">{formatSize(copy.bytes)}</span>
        </button>
      </li>
    {/each}
  </ul>
{/if}
