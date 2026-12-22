<script setup lang="ts">
const props = defineProps<{ url: string }>()

const parts = computed(() => readableUrl(props.url))
</script>

<template>
  <!-- One click selects all of it. The parts stay on one line here, or spaces would come between them. -->
  <code class="block max-h-32 overflow-y-auto text-xs text-muted select-all wrap-anywhere">{{ parts.beforeHost }}<strong class="font-semibold text-highlighted">{{ parts.host }}</strong>{{ parts.afterHost }}</code>
</template>
