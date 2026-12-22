<script setup lang="ts">
import type { AlertProps } from '@nuxt/ui'

/** Says why Messages couldn't be read, and offers the way on that fits the cause. */
const props = defineProps<{
  mailboxName: string
  /** What to say when the cause is none of the known ones, such as "The Message couldn't be loaded". */
  title: string
  /** What `useApiFetch` gave. */
  error: unknown
  isRetrying: boolean
}>()

const emit = defineEmits<{
  retry: []
  /** The administrator wants a fresh list, because what they looked for is gone. */
  startOver: []
}>()

type Failure = Pick<AlertProps, 'title' | 'description' | 'actions'>

const neutralButton = { color: 'neutral', variant: 'outline' } as const

const failure = computed<Failure>(() => {
  const error = readApiError(props.error)
  const retry = { ...neutralButton, label: 'Try again', loading: props.isRetrying, onClick: () => emit('retry') }
  const startOver = { ...neutralButton, label: 'Show the newest Messages', onClick: () => emit('startOver') }
  const goToMailboxes = { ...neutralButton, label: 'Go to Mailboxes', to: '/mailboxes' }
  const goToInbox = { ...neutralButton, label: 'Show the Inbox', to: mailboxLocation(props.mailboxName) }

  switch (error.code) {
    case 'mailbox_unreachable': {
      const { title, advice } = explainConnectionFailure(error)
      return { title, description: advice, actions: [retry, goToMailboxes] }
    }
    case 'mailbox_login_rejected': {
      const { title, advice } = explainConnectionFailure(error)
      return {
        title,
        description: `${advice} The service doesn't sign in again until you enter a new password or a connection test succeeds.`,
        actions: [goToMailboxes],
      }
    }
    case 'mailbox_password_unreadable': {
      const { title, advice } = explainConnectionFailure(error)
      return { title, description: advice, actions: [goToMailboxes] }
    }
    case 'mailbox_not_found':
      return {
        title: `There is no Mailbox called "${props.mailboxName}"`,
        description: 'It may have been renamed or removed.',
        actions: [goToMailboxes],
      }
    case 'folder_not_found':
      return {
        title: 'This folder can\'t be opened',
        description: 'It may have been renamed or removed.',
        actions: [goToInbox],
      }
    case 'message_not_found':
      return {
        title: 'This Message isn\'t in the folder any more',
        description: 'It was moved or deleted after the list was loaded.',
        actions: [startOver],
      }
  }
  if (error.field === 'cursor') {
    return {
      title: 'This part of the list is out of date',
      description: 'The mail server has replaced the folder since the list was loaded.',
      actions: [startOver],
    }
  }
  return { title: props.title, description: error.message, actions: [retry] }
})
</script>

<template>
  <UAlert
    v-bind="failure"
    role="alert"
    color="error"
    variant="subtle"
    icon="i-lucide-circle-alert"
    :ui="{ title: 'wrap-anywhere' }"
  />
</template>
