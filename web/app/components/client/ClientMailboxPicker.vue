<script setup lang="ts">
defineProps<{ error?: string }>()

/** Names of the chosen Mailboxes. */
const selected = defineModel<string[]>({ required: true })

const { data, status, error: loadError, refresh } = useMailboxList()
const mailboxes = computed(() => data.value?.mailboxes ?? [])
const isNothingRegistered = computed(() => status.value === 'success' && mailboxes.value.length === 0)

// A short list is read faster than it is searched.
const longestListWithoutSearch = 8

const search = ref('')
const items = computed(() => mailboxes.value
  .filter(({ name }) => name.toLowerCase().includes(search.value.trim().toLowerCase()))
  .map(({ name, username, loginStatus }) => ({
    value: name,
    label: name,
    description: username,
    isRejected: loginStatus === 'rejected',
  })),
)
</script>

<template>
  <LoadFailure
    v-if="loadError"
    title="The Mailboxes couldn't be loaded"
    :description="readApiError(loadError).message"
    :is-retrying="status === 'pending'"
    @retry="refresh()"
  />
  <div
    v-else-if="isNothingRegistered"
    class="space-y-1 rounded-md bg-stripe p-4 text-sm"
  >
    <p class="font-semibold text-highlighted">
      No Mailboxes are registered yet
    </p>
    <p>
      <ULink
        :to="addMailboxPath"
        class="font-semibold text-highlighted underline"
      >Add a Mailbox</ULink>, then choose it here. Without one, the Client can't Poll anything yet.
    </p>
  </div>
  <LoadingNote v-else-if="!data">
    Loading Mailboxes
  </LoadingNote>
  <UFormField
    v-else
    :help="selected.length === 0 ? 'Without a Mailbox, the Client can\'t Poll anything yet.' : undefined"
    :error="error"
  >
    <UInput
      v-if="mailboxes.length > longestListWithoutSearch"
      v-model="search"
      size="lg"
      icon="i-lucide-search"
      placeholder="Search by name"
      aria-label="Search Mailboxes"
      class="mb-3 w-full"
    />
    <p
      v-if="items.length === 0"
      class="text-sm text-muted"
    >
      No Mailbox has this in its name.
    </p>
    <UCheckboxGroup
      v-model="selected"
      :items="items"
      variant="table"
      aria-label="Mailboxes"
      :ui="{ fieldset: 'flex-col', item: 'bg-default wrap-anywhere', label: 'font-semibold text-highlighted' }"
    >
      <template #description="{ item }">
        <span
          v-if="item.isRejected"
          class="flex gap-2 text-default"
        >
          <StatusMark tone="failed" />
          Login rejected. Nobody can Poll it until that is fixed.
        </span>
        <template v-else>
          {{ item.description }}
        </template>
      </template>
    </UCheckboxGroup>
  </UFormField>
</template>
