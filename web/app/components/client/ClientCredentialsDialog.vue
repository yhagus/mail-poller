<script setup lang="ts">
/**
 * Shows the client ID and secret of `client`, the only time that anybody sees the secret.
 * Closing sets `client` to `null`, so the secret is gone. Only its button closes the
 * dialog, because an accident can't be undone.
 */
const client = defineModel<IssuedClient | null>({ required: true })

function dropSecret() {
  client.value = null
}

// Browsers can keep a page in memory after leaving it, and show it again on Back.
onMounted(() => window.addEventListener('pagehide', dropSecret))
onBeforeUnmount(() => window.removeEventListener('pagehide', dropSecret))
</script>

<template>
  <UModal
    v-if="client"
    open
    :title="`Credentials of ${client.name}`"
    description="Give both to the person who uses this Client."
    :dismissible="false"
    :close="false"
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <div class="space-y-4">
        <UAlert
          color="warning"
          variant="subtle"
          icon="i-lucide-triangle-alert"
          title="Copy the client secret now"
          description="It can't be shown again. If it gets lost, replace it with a new one."
          :ui="{ title: 'text-highlighted', description: 'text-default' }"
        />
        <ClientCredential
          name="client ID"
          :value="client.clientId"
        />
        <ClientCredential
          name="client secret"
          :value="client.clientSecret"
        />
      </div>
    </template>
    <template #footer>
      <UButton @click="dropSecret">
        Done
      </UButton>
    </template>
  </UModal>
</template>
