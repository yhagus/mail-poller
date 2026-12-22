<script setup lang="ts">
useHead({ title: 'Clients' })

const { $api } = useNuxtApp()

const { data, status, error, refresh } = useApiFetch<{ clients: ManagedClient[] }>('/clients')
const isLoading = computed(() => status.value === 'pending')

const isCreating = ref(false)
const change = shallowRef<ClientChange | null>(null)
const clientToChange = shallowRef<ManagedClient | null>(null)

// Holds a client secret, which must not outlive this page: never keep it anywhere else.
const issuedClient = shallowRef<IssuedClient | null>(null)

// The credentials replace another dialog, which is gone when they close. Without this, the
// focus would be lost.
const createButton = useTemplateRef('createButton')
watch(issuedClient, (client) => {
  if (!client) createButton.value?.$el.focus()
}, { flush: 'post' })

async function createClient(fields: ClientFields): Promise<void> {
  showCredentials(await $api<IssuedClient>('/clients', { method: 'POST', body: fields }))
}

function startChange(chosenChange: ClientChange, client: ManagedClient): void {
  change.value = chosenChange
  clientToChange.value = client
}

function showCredentials(client: IssuedClient): void {
  issuedClient.value = client
  void refresh()
}

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
</script>

<template>
  <UDashboardPanel id="clients">
    <template #header>
      <UDashboardNavbar title="Clients">
        <template #right>
          <UButton
            color="neutral"
            variant="ghost"
            icon="i-lucide-refresh-cw"
            :loading="isLoading"
            @click="refresh()"
          >
            Refresh
          </UButton>
          <UButton
            ref="createButton"
            icon="i-lucide-plus"
            @click="isCreating = true"
          >
            Create Client
          </UButton>
        </template>
      </UDashboardNavbar>
    </template>

    <template #body>
      <UAlert
        v-if="error"
        role="alert"
        color="error"
        variant="subtle"
        icon="i-lucide-circle-alert"
        title="The Clients couldn't be loaded"
        :description="readApiError(error).message"
        :actions="[{ label: 'Try again', color: 'neutral', variant: 'outline', onClick: () => refresh() }]"
      />

      <template v-else>
        <ClientTable
          :clients="data?.clients ?? []"
          :is-loading="isLoading"
          @choose="startChange"
        >
          <template #empty>
            <UEmpty
              variant="naked"
              icon="i-lucide-key-round"
              title="No Clients yet"
              description="Create one for each QA engineer, so that everyone has their own access."
            />
          </template>
        </ClientTable>
        <p class="text-xs text-muted">
          Times are in your time zone, {{ timeZone }}. A Client may have been used up to a minute later than shown.
        </p>
      </template>

      <ClientFormDialog
        v-model:open="isCreating"
        title="Create Client"
        submit-label="Create Client"
        :initial-fields="{ name: '', mailboxes: [] }"
        :save="createClient"
      />
      <ClientChangeDialog
        v-if="clientToChange"
        v-model="change"
        :client="clientToChange"
        @changed="refresh()"
        @issued="showCredentials"
      />
      <ClientCredentialsDialog v-model="issuedClient" />
    </template>
  </UDashboardPanel>
</template>
