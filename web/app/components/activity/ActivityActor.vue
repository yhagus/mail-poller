<script setup lang="ts">
/** Says who did what an entry is about, and leads to the Client if it was one. */
defineProps<{ entry: ActivityEntry }>()
</script>

<template>
  <div class="wrap-anywhere">
    <template v-if="entry.actor === 'client' && entry.client">
      <ULink
        :to="clientPath(entry.client.clientId)"
        class="text-default underline decoration-current/40 hover:text-highlighted hover:decoration-current"
      >
        {{ entry.client.name }}
      </ULink>
      <span class="font-mono text-[0.75rem] text-muted block sm:max-xl:ms-2 sm:max-xl:inline">{{ entry.client.clientId }}</span>
    </template>
    <template v-else>
      {{ entry.actor }}
    </template>
  </div>
</template>
