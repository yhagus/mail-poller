<script setup lang="ts">
defineProps<{ outcome: string }>()
</script>

<template>
  <UBadge
    :color="outcome === successOutcome ? 'neutral' : 'error'"
    variant="subtle"
  >
    {{ outcome }}
  </UBadge>
</template>
