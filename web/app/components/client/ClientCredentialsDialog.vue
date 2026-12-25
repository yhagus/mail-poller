<script setup lang="ts">
/**
 * Shows the client ID and secret of `client`, the only time that anybody sees the secret.
 * Closing sets `client` to `null`, so the secret is gone. Only its button closes the
 * dialog, because an accident can't be undone.
 */
const client = defineModel<IssuedClient | null>({ required: true })

const environment = computed(() =>
  client.value
    ? describeEnvironment(window.location.origin, client.value.clientId, client.value.clientSecret)
    : '',
)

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
    description="Give them to the person who uses this Client."
    :dismissible="false"
    :close="false"
    :ui="{ content: 'max-w-2xl', footer: 'justify-end' }"
  >
    <template #body>
      <div class="space-y-6">
        <div class="rounded-md bg-caution-400 p-4 text-sm text-turf-900">
          <p class="font-bold">
            Copy the client secret now
          </p>
          <p>It can't be shown again. If it gets lost, replace it with a new one.</p>
        </div>
        <ClientCredential
          name="client ID"
          :value="client.clientId"
        />
        <ClientCredential
          name="client secret"
          :value="client.clientSecret"
        />
        <div class="dark pitch space-y-3 rounded-xl bg-pitch-900 p-4">
          <div class="flex items-start justify-between gap-3">
            <p class="py-1 text-sm font-semibold">
              All of it for a test run
            </p>
            <CopyButton
              :value="environment"
              name="environment variables"
            />
          </div>
          <pre class="overflow-x-auto pb-1 text-xs leading-relaxed select-all">{{ environment }}</pre>
        </div>
      </div>
    </template>
    <template #footer>
      <UButton
        size="lg"
        @click="dropSecret"
      >
        Done
      </UButton>
    </template>
  </UModal>
</template>
