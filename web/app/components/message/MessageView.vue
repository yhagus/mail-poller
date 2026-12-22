<script setup lang="ts">
/** The open Message. Give it another `key` for another Message. */
const props = defineProps<{
  mailboxName: string
  view: MailboxView
}>()

const emit = defineEmits<{ startOver: [] }>()

const url = messageUrl(props.mailboxName, props.view)
const { data: opened, status, error, refresh } = useApiFetch<OpenedMessage>(url, { key: url })

const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
</script>

<template>
  <MailboxReadFailure
    v-if="error"
    :mailbox-name="mailboxName"
    title="The Message couldn't be loaded"
    :error="error"
    :is-retrying="status === 'pending'"
    @retry="refresh()"
    @start-over="emit('startOver')"
  />
  <LoadingNote v-else-if="!opened">
    Loading the Message
  </LoadingNote>
  <article
    v-else
    class="max-w-4xl space-y-6"
  >
    <header class="space-y-3">
      <!-- The sender decides how long these are. -->
      <h2 class="max-h-28 overflow-y-auto text-lg font-semibold text-highlighted wrap-anywhere">
        {{ describeSubject(opened.message.subject) }}
      </h2>
      <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
        <dt class="text-muted">
          From
        </dt>
        <dd class="max-h-28 overflow-y-auto wrap-anywhere">
          {{ opened.message.sender ? describeAddress(opened.message.sender) : 'No sender' }}
        </dd>
        <dt class="text-muted">
          To
        </dt>
        <dd class="max-h-28 overflow-y-auto wrap-anywhere">
          {{ opened.message.recipients.map(describeAddress).join(', ') || 'No recipients' }}
        </dd>
        <dt class="text-muted">
          Arrived
        </dt>
        <dd>
          <time :datetime="opened.message.receivedAt">{{ formatLocalTime(opened.message.receivedAt) }}</time>
          <span class="text-muted"> ({{ timeZone }})</span>
        </dd>
      </dl>
    </header>

    <MessageOtp :otp="opened.otp" />
    <MessageLinks :links="opened.links" />
    <MessageBody
      :message="opened.message"
      :text-from-html="opened.textFromHtml"
    />
  </article>
</template>
