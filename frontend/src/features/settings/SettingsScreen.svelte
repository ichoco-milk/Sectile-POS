<script lang="ts">
  import {
    CodeXml,
    DatabaseBackup,
    Languages,
    Moon,
    PackageMinus,
    PackagePlus,
    ReceiptText,
    ScrollText,
    Sun,
  } from '@lucide/svelte'
  import { createExamples, deleteExamples } from '$features/inventory'
  import { developerMode } from '$shared/developerMode.svelte'
  import { i18n, languageOptions } from '$shared/i18n/i18n.svelte'
  import { hrefTo, paths } from '$shared/routing/paths'
  import { theme } from '$shared/theme.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import KeypadGrid, { type KeypadOption } from '$shared/ui/KeypadGrid.svelte'
  import Screen from '$shared/ui/Screen.svelte'

  /** Enough for about twenty pages of the inventory. */
  const EXAMPLE_COUNT = 500

  const t = $derived(i18n.t.settings)

  let addDialog: ConfirmDialog
  let deleteDialog: ConfirmDialog

  const showInventory = () => (location.hash = hrefTo(paths.inventory))

  const languageIndex = $derived(languageOptions.findIndex(({ value }) => value === i18n.language))

  function useNextLanguage() {
    i18n.language = languageOptions[(languageIndex + 1) % languageOptions.length].value
  }

  const developerOptions: KeypadOption[] = $derived([
    { digits: ['1'], label: t.logs, Icon: ScrollText, tone: 'slate', href: hrefTo(paths.logs) },
    { digits: ['2'], label: t.addExamples, Icon: PackagePlus, tone: 'amber', onclick: () => addDialog.open() },
    { digits: ['3'], label: t.deleteExamples, Icon: PackageMinus, tone: 'pink', onclick: () => deleteDialog.open() },
  ])

  const options: KeypadOption[] = $derived([
    {
      digits: ['7'],
      label: t.language,
      value: languageOptions[languageIndex].label,
      Icon: Languages,
      tone: 'blue',
      disabled: languageOptions.length === 1,
      onclick: useNextLanguage,
    },
    {
      digits: ['8'],
      label: t.theme,
      value: theme.isAutomatic ? t.automaticTheme(t.themes[theme.current]) : t.themes[theme.current],
      Icon: theme.current === 'light' ? Sun : Moon,
      tone: 'amber',
      onclick: theme.next,
    },
    {
      digits: ['9'],
      label: t.developerMode,
      value: developerMode.isOn ? t.on : t.off,
      Icon: CodeXml,
      tone: 'violet',
      onclick: () => (developerMode.isOn = !developerMode.isOn),
    },
    { digits: ['4'], label: t.backup, Icon: DatabaseBackup, tone: 'pink', href: hrefTo(paths.backup) },
    { digits: ['5'], label: t.receipt, Icon: ReceiptText, tone: 'green', href: hrefTo(paths.receiptSettings) },
    ...(developerMode.isOn ? developerOptions : []),
  ])
</script>

<Screen title={t.title} backHref={hrefTo(paths.home)}>
  <KeypadGrid {options} />
</Screen>

<ConfirmDialog
  bind:this={addDialog}
  danger={false}
  question={t.addExamplesQuestion(EXAMPLE_COUNT)}
  warning={t.addExamplesWarning}
  confirmLabel={t.addExamplesConfirm}
  action={() => createExamples(EXAMPLE_COUNT)}
  onsuccess={showInventory}
/>

<ConfirmDialog
  bind:this={deleteDialog}
  question={t.deleteExamplesQuestion}
  warning={t.deleteExamplesWarning}
  confirmLabel={t.deleteExamples}
  action={deleteExamples}
  onsuccess={showInventory}
/>
