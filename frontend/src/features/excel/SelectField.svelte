<script lang="ts" generics="T extends string | number">
  import Field, { boxClass } from '$shared/ui/Field.svelte'

  type Props = {
    label: string
    options: { value: T; label: string }[]
    value: T
    onchange?: () => void
  }

  let { label, options, value = $bindable(), onchange }: Props = $props()
</script>

<Field {label}>
  {#snippet control({ id })}
    <span class={boxClass}>
      <select {id} bind:value {onchange} class="w-full min-w-0 truncate bg-surface py-2 outline-none">
        {#each options as option (option.value)}
          <option value={option.value}>{option.label}</option>
        {/each}
      </select>
    </span>
  {/snippet}
</Field>
