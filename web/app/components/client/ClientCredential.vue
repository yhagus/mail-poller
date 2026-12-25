<script setup lang="ts">
defineProps<{
  /** Such as "client ID". */
  name: string
  value: string
}>()
</script>

<template>
  <div class="space-y-1">
    <div class="flex items-start justify-between gap-3">
      <p class="shrink-0 py-1 text-sm font-semibold text-highlighted first-letter:uppercase">
        {{ name }}
      </p>
      <CopyButton
        :value="value"
        :name="name"
      />
    </div>
    <!-- One click selects all of it, for when the button can't copy. -->
    <code class="block text-sm text-default select-all wrap-anywhere">{{ value }}</code>
  </div>
</template>
