<script setup lang="ts">
defineProps<{ mailboxes: string[] }>()
</script>

<template>
  <ul
    v-if="mailboxes.length > 0"
    class="flex flex-wrap gap-x-3 gap-y-1"
  >
    <li
      v-for="mailbox in mailboxes"
      :key="mailbox"
    >
      <ULink
        :to="mailboxPath(mailbox)"
        class="text-default underline decoration-current/40 wrap-anywhere hover:text-highlighted hover:decoration-current"
      >
        {{ mailbox }}
      </ULink>
    </li>
  </ul>
  <p v-else>
    None. Can't Poll anything yet.
  </p>
</template>
