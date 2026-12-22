<script setup lang="ts">
defineProps<{ time: string | null }>()
</script>

<template>
  <LocalTime
    v-if="time"
    :time="time"
  />
  <span v-else>Never</span>
</template>
