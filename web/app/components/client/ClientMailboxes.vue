<script setup lang="ts">
defineProps<{ mailboxes: string[] }>()
</script>

<template>
  <ul
    v-if="mailboxes.length > 0"
    class="flex flex-wrap gap-1"
  >
    <li
      v-for="mailbox in mailboxes"
      :key="mailbox"
    >
      <UBadge
        color="neutral"
        variant="subtle"
        class="wrap-anywhere"
      >
        {{ mailbox }}
      </UBadge>
    </li>
  </ul>
  <p v-else>
    None. Can't Poll anything yet.
  </p>
</template>
