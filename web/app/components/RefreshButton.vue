<script setup lang="ts">
/** Loads what a page shows again. It goes in the page's bar, which has no room for its label on a phone. */
defineProps<{ isLoading: boolean }>()

const emit = defineEmits<{ refresh: [] }>()
</script>

<template>
  <UButton
    color="neutral"
    variant="ghost"
    size="lg"
    icon="i-lucide-refresh-cw"
    aria-label="Refresh"
    :loading="isLoading"
    @click="emit('refresh')"
  >
    <span class="max-sm:hidden">Refresh</span>
  </UButton>
</template>
