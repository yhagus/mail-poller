<script setup lang="ts">
const clientId = String(useRoute().params.clientId)

const { $api } = useNuxtApp()
const toast = useToast()

const { data: list, status, error, refresh } = useClientList()
const client = computed(() => list.value?.clients.find(listed => listed.clientId === clientId) ?? null)
const title = computed(() => client.value?.name ?? 'Client')

useHead({ title })

const pollClock = useTemplateRef('pollClock')

function handleRefresh() {
  return Promise.all([refresh(), pollClock.value?.refresh()])
}

async function saveFields(fields: ClientFields): Promise<void> {
  await $api(clientPath(clientId), { method: 'PATCH', body: fields })
  toast.add({ title: `${fields.name} was saved`, icon: 'i-lucide-check', color: 'success' })
  await navigateTo('/clients')
}

const change = shallowRef<ClientChange | null>(null)

// Holds a client secret, which must not outlive this page: never keep it anywhere else.
const issuedClient = shallowRef<IssuedClient | null>(null)
</script>

<template>
  <DashboardPage
    :title="title"
    :parent="{ label: 'All Clients', to: '/clients' }"
  >
    <template #refresh>
      <RefreshButton
        :is-loading="status === 'pending'"
        @refresh="handleRefresh"
      />
    </template>
    <template #head>
      <PollClock
        ref="pollClock"
        :client-id="clientId"
      />
    </template>

    <template v-if="client">
      <div
        v-if="client.revokedAt"
        class="max-w-xl space-y-4"
      >
        <div class="flex gap-2 font-semibold text-highlighted">
          <UIcon
            name="i-lucide-ban"
            class="size-4 h-[1lh] shrink-0"
          />
          <span>Revoked on <LocalTime :time="client.revokedAt" /></span>
        </div>
        <p class="text-sm">
          Nothing can use this Client any more, and that is final. A test that still has its credentials gets the error
          <code>unauthorized</code>. Create another Client for it.
        </p>
        <ClientCredential
          name="client ID"
          :value="client.clientId"
        />
      </div>
      <template v-else>
        <div class="grid items-start gap-x-10 gap-y-8 lg:grid-cols-[minmax(0,36rem)_minmax(0,23rem)]">
          <ClientForm
            submit-label="Save changes"
            :initial-fields="{ name: client.name, mailboxes: client.mailboxes }"
            :save="saveFields"
          />
          <ClientAccess
            :client="client"
            @replace-secret="change = 'replaceSecret'"
          />
        </div>
        <DangerZone
          title="Revoke this Client"
          description="It loses access at once, and tests that use it fail. Revoking is final and can't be undone."
        >
          <UButton
            color="error"
            variant="outline"
            size="lg"
            icon="i-lucide-ban"
            @click="change = 'revoke'"
          >
            Revoke Client
          </UButton>
        </DangerZone>
      </template>
      <ClientChangeDialog
        v-model="change"
        :client="client"
        @revoked="refresh()"
        @issued="issued => { issuedClient = issued }"
      />
      <ClientCredentialsDialog v-model="issuedClient" />
    </template>
    <LoadFailure
      v-else-if="error"
      title="The Client couldn't be loaded"
      :description="readApiError(error).message"
      :is-retrying="status === 'pending'"
      @retry="refresh()"
    />
    <LoadFailure
      v-else-if="list"
      title="There is no such Client"
      description="No Client has the ID in the address of this page."
      :can-retry="false"
      :is-retrying="false"
      :other-actions="[{ label: 'Go to Clients', to: '/clients' }]"
    />
    <LoadingNote v-else>
      Loading the Client
    </LoadingNote>
  </DashboardPage>
</template>
