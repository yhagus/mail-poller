<script setup lang="ts">
/** Says that there is nothing to show, and what comes next. */
defineProps<{ title: string, description?: string }>()
</script>

<template>
  <div class="sheet space-y-2 p-6">
    <p class="wide text-xl leading-tight text-highlighted">
      {{ title }}
    </p>
    <p
      v-if="description"
      class="max-w-prose text-sm text-muted"
    >
      {{ description }}
    </p>
  </div>
</template>
