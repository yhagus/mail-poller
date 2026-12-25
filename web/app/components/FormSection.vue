<script setup lang="ts">
/** Fields of a form that belong together. */
defineProps<{ title: string, description?: string }>()
</script>

<template>
  <fieldset class="min-w-0 space-y-4">
    <legend class="wide text-lg leading-tight text-highlighted">
      {{ title }}
    </legend>
    <p
      v-if="description"
      class="-mt-3 text-sm text-muted"
    >
      {{ description }}
    </p>
    <slot />
  </fieldset>
</template>
