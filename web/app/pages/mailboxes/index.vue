<script setup lang="ts">
useHead({ title: 'Mailboxes' })
</script>

<template>
  <UDashboardPanel id="mailboxes">
    <template #header>
      <UDashboardNavbar title="Mailboxes" />
    </template>
    <template #body>
      <UEmpty
        icon="i-lucide-mailbox"
        title="Not available yet"
        description="Mailboxes can't be managed in the dashboard yet. Use the HTTP API."
      />
    </template>
  </UDashboardPanel>
</template>
