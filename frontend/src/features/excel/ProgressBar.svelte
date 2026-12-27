<script lang="ts">
  let { label }: { label: string } = $props()
</script>

<div role="progressbar" aria-label={label} class="h-1.5 overflow-hidden rounded-full bg-line">
  <div class="h-full w-1/3 animate-slide rounded-full bg-accent"></div>
</div>
