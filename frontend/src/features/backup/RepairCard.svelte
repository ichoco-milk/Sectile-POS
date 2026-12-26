<script lang="ts">
  import type { RepairResponse } from '$contract'
  import { network } from '$features/devices'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Button from '$shared/ui/Button.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { repairData } from './api'

  type Props = {
    isDamaged: boolean
    onrepaired: () => void
  }

  let { isDamaged, onrepaired }: Props = $props()

  const t = $derived(i18n.t.backup)

  let result = $state.raw<RepairResponse>()
  let dialog: ConfirmDialog

  async function repair() {
    result = await repairData()
    await network.refresh()
  }

  function describe({ lostChanges, lostPhotos, isOutOfNetwork, isEmpty }: RepairResponse): string[] {
    const isJoined = network.current?.isJoined ?? false
    if (isEmpty) return [isJoined ? t.nothingRepairedInNetwork : t.nothingRepaired]
    const lines: string[] = []
    if (lostChanges > 0) lines.push(`${t.lostChanges(lostChanges)} ${isJoined ? t.lostInNetwork : t.lostHere}`)
    if (lostPhotos > 0) lines.push(t.lostPhotos(lostPhotos))
    if (isOutOfNetwork) lines.push(t.outOfNetwork)
    return lines.length > 0 ? lines : [t.allRepaired]
  }
</script>

{#if isDamaged}
  <section class="flex flex-col items-start gap-3 rounded-xl bg-surface p-4 shadow-card">
    <h2 class="text-lg font-bold text-danger">{t.damaged}</h2>
    <p class="text-ink-muted">{t.repairExplanation}</p>
    <Button primary digit="9" label={t.repair} onclick={() => dialog.open()} />
  </section>
{:else if result}
  <section role="status" class="flex flex-col gap-2 rounded-xl bg-surface p-4 shadow-card">
    <h2 class="text-lg font-bold">{result.isEmpty ? t.notRepaired : t.repaired}</h2>
    {#each describe(result) as line (line)}
      <p>{line}</p>
    {/each}
  </section>
{/if}

<ConfirmDialog
  bind:this={dialog}
  question={t.repairQuestion}
  warning={t.repairWarning}
  progress={t.repairing}
  confirmLabel={t.repair}
  danger={false}
  action={repair}
  onsuccess={onrepaired}
/>
