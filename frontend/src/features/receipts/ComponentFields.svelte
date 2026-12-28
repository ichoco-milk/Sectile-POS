<script lang="ts">
  import type { ReceiptComponent } from '$contract'
  import { i18n } from '$shared/i18n/i18n.svelte'
  import Choice from '$shared/ui/Choice.svelte'
  import TextField from '$shared/ui/TextField.svelte'
  import { readOptions, type Definition } from './components/definition'
  import ImageField from './ImageField.svelte'

  type Props = {
    definition: Definition
    /** What the user writes changes it at once. */
    component: ReceiptComponent
    images: Record<string, string>
  }

  let { definition, component = $bindable(), images = $bindable() }: Props = $props()

  const MAX_TEXT_CHARS = 500

  const t = $derived(i18n.t.receipts)
  const options = $derived(readOptions(definition, component.options, t))

  /** What is written, although it cannot be. */
  const written = (key: string) => {
    const value = component.options[key]
    return typeof value === 'string' ? value : options[key]
  }

  function addImage(key: string, url: string) {
    // One never changes: another one has another ID.
    const id = crypto.randomUUID()
    images[id] = url
    component.options[key] = id
  }
</script>

{#each Object.entries(definition.fields) as [key, field] (key)}
  {#if field.kind === 'text'}
    <TextField
      digit="7"
      label={field.label(t)}
      hint={field.hint?.(t)}
      maxlength={MAX_TEXT_CHARS}
      error={written(key).trim() ? undefined : field.missing?.(t)}
      bind:value={() => written(key), (text) => (component.options[key] = text)}
    />
  {:else if field.kind === 'choice'}
    <Choice
      label={field.label(t)}
      options={field.options.map(({ value, label }) => ({ value, label: label(t) }))}
      bind:value={() => options[key], (value) => (component.options[key] = value)}
    />
  {:else}
    <ImageField label={field.label(t)} hasImage={Boolean(images[options[key]])} onchoose={(url) => addImage(key, url)} />
  {/if}
{/each}
