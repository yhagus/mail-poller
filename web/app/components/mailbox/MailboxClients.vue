<script setup lang="ts">
/** Names the Clients that can Poll a Mailbox, or leads to creating the first one. */
defineProps<{
  mailboxName: string
  /** `null` as long as they aren't known. */
  clients: ManagedClient[] | null
}>()
</script>

<template>
  <ul
    v-if="clients && clients.length > 0"
    class="flex flex-wrap gap-x-3 gap-y-1"
  >
    <li
      v-for="client in clients"
      :key="client.clientId"
    >
      <ULink
        :to="clientPath(client.clientId)"
        class="text-default underline decoration-current/40 wrap-anywhere hover:text-highlighted hover:decoration-current"
      >
        {{ client.name }}
      </ULink>
    </li>
  </ul>
  <p v-else-if="clients">
    No Client can Poll it.
    <ULink
      :to="createClientLocation(mailboxName)"
      class="font-semibold text-highlighted underline"
    >Create one</ULink>
  </p>
</template>
