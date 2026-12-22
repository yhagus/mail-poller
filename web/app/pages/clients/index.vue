<script setup lang="ts">
useHead({ title: 'Clients' })
</script>

<template>
  <UDashboardPanel id="clients">
    <template #header>
      <UDashboardNavbar title="Clients" />
    </template>
    <template #body>
      <UEmpty
        icon="i-lucide-key-round"
        title="Not available yet"
        description="Clients can't be managed in the dashboard yet. Use the HTTP API."
      />
    </template>
  </UDashboardPanel>
</template>
