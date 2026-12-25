<script setup lang="ts">
useHead({ title: 'Mailboxes' })

const { $api } = useNuxtApp()

const { data: list, status, error, refresh } = useMailboxList()
const { data: clientList, refresh: refreshClients } = useClientList()
const pollClock = useTemplateRef('pollClock')

const isLoading = computed(() => status.value === 'pending')
const mailboxes = computed(() => list.value?.mailboxes ?? [])
const isEmpty = computed(() => list.value?.mailboxes.length === 0)

const summary = computed(() => {
  const count = mailboxes.value.length
  const rejected = mailboxes.value.filter(({ loginStatus }) => loginStatus === 'rejected').length
  const all = count === 1 ? '1 Mailbox' : `${count} Mailboxes`
  return rejected === 0 ? all : `${all}, ${rejected} can't sign in`
})

function handleRefresh() {
  return Promise.all([refresh(), refreshClients(), pollClock.value?.refresh()])
}

const isRemovalOpen = ref(false)
const nameToRemove = ref('')

function askToRemove(mailbox: Mailbox) {
  nameToRemove.value = mailbox.name
  isRemovalOpen.value = true
}

async function removeMailbox() {
  await $api(mailboxPath(nameToRemove.value), { method: 'DELETE' })
  refresh()
}
</script>

<template>
  <DashboardPage title="Mailboxes">
    <template #refresh>
      <RefreshButton
        :is-loading="isLoading"
        @refresh="handleRefresh"
      />
    </template>
    <template #actions>
      <UButton
        :to="addMailboxPath"
        size="lg"
        icon="i-lucide-plus"
      >
        Add Mailbox
      </UButton>
    </template>

    <template #head>
      <PollClock ref="pollClock" />
    </template>

    <LoadFailure
      v-if="error"
      title="The Mailboxes couldn't be loaded"
      :description="readApiError(error).message"
      :is-retrying="isLoading"
      @retry="refresh()"
    />
    <EmptyNote
      v-else-if="isEmpty"
      title="No Mailboxes yet"
      description="Add the Mailbox that receives your application's emails. Then create a Client, so that a test can Poll it."
    />
    <section
      v-else
      aria-labelledby="mailbox-summary"
      class="space-y-3"
    >
      <h2
        id="mailbox-summary"
        class="wide text-xl text-highlighted"
      >
        {{ list ? summary : 'Mailboxes' }}
      </h2>
      <MailboxTable
        :mailboxes="mailboxes"
        :clients="clientList?.clients ?? null"
        :is-loading="isLoading"
        @remove="askToRemove"
      />
    </section>

    <MailboxRemovalDialog
      v-model:open="isRemovalOpen"
      :mailbox-name="nameToRemove"
      :action="removeMailbox"
    />
  </DashboardPage>
</template>
