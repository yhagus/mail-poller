<script setup lang="ts">
defineProps<{ outcome: string }>()
</script>

<template>
  <span class="inline-flex min-w-0 gap-2 font-semibold wrap-anywhere text-highlighted">
    <StatusMark :tone="outcomeTone(outcome)" />
    {{ outcome }}
  </span>
</template>
