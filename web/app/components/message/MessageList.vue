<script setup lang="ts">
/** One page of the Messages in a folder. Give it another `key` for another page or folder. */
const props = defineProps<{
  mailboxName: string
  view: MailboxView
}>()

const emit = defineEmits<{ startOver: [] }>()

const url = messagePageUrl(props.mailboxName, props.view)
const { data: page, status, error, refresh } = useApiFetch<MessagePage>(url, { key: url })

/** Leaves out names: tests tell their emails apart by address. */
function describeRecipients({ recipients }: MessageHeader): string {
  if (recipients.length === 0) return 'No recipients'
  return `To ${revealDirectionMarks(recipients.map(recipient => recipient.address).join(', '))}`
}
</script>

<template>
  <MailboxReadFailure
    v-if="error"
    class="m-4 w-auto"
    :mailbox-name="mailboxName"
    title="The Messages couldn't be loaded"
    :error="error"
    :is-retrying="status === 'pending'"
    @retry="refresh()"
    @start-over="emit('startOver')"
  />
  <LoadingNote
    v-else-if="!page"
    class="p-4"
  >
    Loading Messages
  </LoadingNote>
  <div v-else>
    <EmptyNote
      v-if="page.messages.length === 0"
      class="p-5"
      title="No Messages in this folder"
      description="Refresh to check for new ones."
    />
    <ul
      v-else
      class="space-y-1 p-2"
    >
      <li
        v-for="header in page.messages"
        :key="header.id"
      >
        <ULink
          raw
          :to="mailboxLocation(mailboxName, { ...view, messageId: header.id })"
          :aria-current="header.id === view.messageId ? 'true' : undefined"
          class="block rounded-xl px-3 py-3 text-sm outline-primary focus-visible:outline-2 focus-visible:-outline-offset-2"
          :class="header.id === view.messageId ? 'bg-pitch-100 dark:bg-pitch-900' : 'hover:bg-stripe'"
        >
          <span class="flex items-baseline justify-between gap-3">
            <span class="truncate text-default">{{ nameSender(header.sender) }}</span>
            <LocalTime
              :time="header.receivedAt"
              is-short
              class="shrink-0 text-xs text-muted"
            />
          </span>
          <span class="block truncate font-bold text-highlighted">{{ describeSubject(header.subject) }}</span>
          <span class="block truncate text-xs text-muted">
            {{ describeRecipients(header) }}
          </span>
        </ULink>
      </li>
    </ul>

    <nav
      v-if="view.cursor || page.nextCursor"
      aria-label="Pages of Messages"
      class="flex flex-wrap gap-2 p-4"
    >
      <UButton
        v-if="view.cursor"
        :to="mailboxLocation(mailboxName, { ...view, cursor: '' })"
        color="neutral"
        variant="ghost"
      >
        Newest Messages
      </UButton>
      <UButton
        v-if="page.nextCursor"
        :to="mailboxLocation(mailboxName, { ...view, cursor: page.nextCursor })"
        color="neutral"
        variant="outline"
        trailing-icon="i-lucide-arrow-right"
      >
        Older Messages
      </UButton>
    </nav>
  </div>
</template>
