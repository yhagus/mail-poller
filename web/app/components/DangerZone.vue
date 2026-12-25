<script setup lang="ts">
/** What can't be undone, at the end of a page and away from what is saved often. */
defineProps<{ title: string, description: string }>()
</script>

<template>
  <section class="mt-10 max-w-xl space-y-3">
    <h2 class="wide text-lg leading-tight text-highlighted">
      {{ title }}
    </h2>
    <p class="text-sm text-muted">
      {{ description }}
    </p>
    <slot />
  </section>
</template>
