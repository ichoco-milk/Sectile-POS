<script lang="ts">
  import { untrack } from 'svelte'
  import { ReceiptSizeLarge, ReceiptSizeMedium, ReceiptSizeSmall, type ReceiptSettings } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import { moveInForm } from '$shared/keyboard/arrows'
  import Button from '$shared/ui/Button.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import ConfirmDialog from '$shared/ui/ConfirmDialog.svelte'
  import { focusFirstError } from '$shared/ui/Field.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import ComponentList from './ComponentList.svelte'
  import { componentTypes, definitionOf, type ComponentType } from './components'
  import { applyPreset, hasOwnWork, MAX_COMPONENTS, MAX_IMAGES, newComponent, type PresetName } from './design'
  import { COMMON_WIDTHS, parseWidth } from './paper'

  type Props = {
    id: string
    /** What the user writes changes it at once. A width that cannot be does not. */
    settings: ReceiptSettings
    /** Runs when everything can be saved. */
    onaccept: () => void
  }

  let { id, settings = $bindable(), onaccept }: Props = $props()

  const OTHER = 'other'

  const t = $derived(i18n.t.receipts)
  const presetNames: PresetName[] = ['simple', 'logo', 'compact']
  const offered = componentTypes.filter((type) => !definitionOf(type)?.isNeeded)

  let form: HTMLFormElement
  let list: ComponentList
  let presetDialog: ConfirmDialog
  let preset: PresetName = 'simple'
  // The name is the first thing that a shop needs.
  let open = $state(
    untrack(() => settings.design.components.find(({ type, options }) => type === 'title' && !options.text)?.id),
  )

  // A choice is between texts.
  const initialWidth = untrack(() => settings.design.paperWidthMm)
  let paper = $state(COMMON_WIDTHS.includes(initialWidth) ? String(initialWidth) : OTHER)
  let widthText = $state(String(initialWidth))
  const width = $derived(paper === OTHER ? parseWidth(widthText) : Number(paper))

  /** Shows the fields of a component. */
  export function edit(id: string) {
    open = id
    void list.reveal(id)
  }

  const canAdd = (type: ComponentType) =>
    settings.design.components.length < MAX_COMPONENTS &&
    (type !== 'image' || settings.design.components.filter((component) => component.type === type).length < MAX_IMAGES)

  /** Adds one after that which is open or, without any, at the end. */
  function add(type: ComponentType) {
    const { components } = settings.design
    const added = newComponent(type)
    const after = components.findIndex((component) => component.id === open)
    settings.design.components = components.toSpliced(after < 0 ? components.length : after + 1, 0, added)
    edit(added.id)
  }

  function choosePreset(name: PresetName) {
    preset = name
    if (hasOwnWork(settings.design, settings.images)) presetDialog.open()
    else usePreset()
  }

  function usePreset() {
    settings.design = applyPreset(preset, settings.design, settings.images)
    const logo = settings.design.components.find(({ type, options }) => type === 'image' && !options.image)
    if (logo) edit(logo.id)
    else open = undefined
  }

  function changeWidth() {
    if (width) settings.design.paperWidthMm = width
  }

  /** The first component with a text that is missing. */
  const incomplete = $derived(
    settings.design.components.find(({ type, options }) =>
      Object.entries(definitionOf(type)?.fields ?? {}).some(([key, field]) => {
        const value = options[key]
        return field.kind === 'text' && field.missing && typeof value === 'string' && value.trim() === ''
      }),
    ),
  )

  async function submit(event: SubmitEvent) {
    event.preventDefault()
    if (width && !incomplete) return onaccept()
    if (width && incomplete) {
      open = incomplete.id
      await list.reveal(incomplete.id)
    }
    void focusFirstError(form)
  }
</script>

<form {id} bind:this={form} onsubmit={submit} class="flex flex-col gap-6" {@attach moveInForm(i18n.t.keyboard.move)}>
  <section class="flex flex-col gap-3">
    <h2 class="text-lg font-bold">{t.paper}</h2>
    <Choice
      label={t.paperWidth}
      options={[
        ...COMMON_WIDTHS.map((common) => ({ value: String(common), label: t.millimeters(common) })),
        { value: OTHER, label: t.otherWidth },
      ]}
      bind:value={() => paper, (chosen) => {
        paper = chosen
        changeWidth()
      }}
      hint={t.paperHint}
    />
    {#if paper === OTHER}
      <TextField
        label={t.width}
        numeric
        bind:value={() => widthText, (written) => {
          widthText = written
          changeWidth()
        }}
        error={width ? undefined : t.invalidWidth}
      />
    {/if}
    <Choice
      label={t.textSize}
      options={[
        { value: ReceiptSizeSmall, label: t.sizes.small },
        { value: ReceiptSizeMedium, label: t.sizes.medium },
        { value: ReceiptSizeLarge, label: t.sizes.large },
      ]}
      bind:value={settings.design.textSize}
    />
  </section>
  <section class="flex flex-col gap-3">
    <h2 class="text-lg font-bold">{t.presets}</h2>
    <div class="flex flex-wrap gap-2">
      {#each presetNames as name (name)}<Button label={t.presetNames[name]} onclick={() => choosePreset(name)} />{/each}
    </div>
    <p class="text-sm text-ink-muted">{t.presetsHint}</p>
  </section>
  <section class="flex flex-col gap-3">
    <h2 class="text-lg font-bold">{t.components}</h2>
    <p class="text-sm text-ink-muted">{t.componentsHint}</p>
    <ComponentList
      bind:this={list}
      bind:components={settings.design.components}
      bind:images={settings.images}
      bind:open
    />
  </section>
  <section class="flex flex-col gap-3">
    <h2 class="text-lg font-bold">{t.add}</h2>
    <div class="flex flex-wrap gap-2">
      {#each offered as type (type)}
        {const definition = $derived(definitionOf(type)!)}
        <Button Icon={definition.Icon} label={definition.name(t)} disabled={!canAdd(type)} onclick={() => add(type)} />
      {/each}
    </div>
    <p class="text-sm text-ink-muted">{t.addHint}</p>
  </section>
</form>

<ConfirmDialog
  bind:this={presetDialog}
  question={t.presetQuestion}
  warning={t.presetWarning}
  confirmLabel={t.presetConfirm}
  action={async () => {}}
  onsuccess={usePreset}
/>
