<script lang="ts">
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { readSplit, type SplitKind } from './split'

  type Props = {
    kind: SplitKind
    rows: string
    /** For what has a day. */
    hasMonths?: boolean
    /** Whether to say what is wrong. */
    isChecked: boolean
  }

  let { kind = $bindable(), rows = $bindable(), hasMonths = false, isChecked }: Props = $props()

  const t = $derived(i18n.t.excel.split)
  const options = $derived([
    { value: 'one' as const, label: t.one },
    ...(hasMonths ? [{ value: 'month' as const, label: t.month }] : []),
    { value: 'rows' as const, label: t.rows },
  ])
</script>

<Choice label={t.label} {options} bind:value={kind} />
{#if kind === 'rows'}
  <TextField
    label={t.rowsPerFile}
    numeric
    maxlength={9}
    bind:value={rows}
    status={hasMonths ? t.salesAreWhole : undefined}
    error={isChecked && !readSplit(kind, rows) ? t.wrongRows : undefined}
  />
{/if}
