<script setup lang="ts">
defineProps<{ name: string }>()
</script>

<template>
  <ULink
    :to="mailboxPath(name)"
    class="text-default underline decoration-current/40 wrap-anywhere hover:text-highlighted hover:decoration-current"
  >
    {{ name }}
  </ULink>
</template>
