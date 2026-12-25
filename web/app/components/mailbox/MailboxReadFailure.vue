<script setup lang="ts">
import type { ButtonProps } from '@nuxt/ui'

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

type Failure = {
  title: string
  description: string
  canRetry: boolean
  otherActions: ButtonProps[]
}

const failure = computed<Failure>(() => {
  const error = readApiError(props.error)
  const startOver = { label: 'Show the newest Messages', onClick: () => emit('startOver') }
  const goToMailboxes = { label: 'Go to Mailboxes', to: '/mailboxes' }
  const checkSettings = { label: 'Check its settings', to: mailboxSettingsPath(props.mailboxName) }
  const enterPassword = { label: 'Enter new password', to: mailboxSettingsPath(props.mailboxName) }
  const goToInbox = { label: 'Show the Inbox', to: mailboxLocation(props.mailboxName) }

  switch (error.code) {
    case 'mailbox_unreachable': {
      const { title, advice } = explainConnectionFailure(error)
      return { title, description: advice, canRetry: true, otherActions: [checkSettings] }
    }
    case 'mailbox_login_rejected': {
      const { title, advice } = explainConnectionFailure(error)
      return {
        title,
        description: `${advice} The service doesn't sign in again until you enter a new password or a connection test succeeds.`,
        canRetry: false,
        otherActions: [enterPassword],
      }
    }
    case 'mailbox_password_unreadable': {
      const { title, advice } = explainConnectionFailure(error)
      return { title, description: advice, canRetry: false, otherActions: [enterPassword] }
    }
    case 'mailbox_not_found':
      return {
        title: `There is no Mailbox called "${props.mailboxName}"`,
        description: 'It may have been renamed or removed.',
        canRetry: false,
        otherActions: [goToMailboxes],
      }
    case 'folder_not_found':
      return {
        title: 'This folder can\'t be opened',
        description: 'It may have been renamed or removed.',
        canRetry: false,
        otherActions: [goToInbox],
      }
    case 'message_not_found':
      return {
        title: 'This Message isn\'t in the folder any more',
        description: 'It was moved or deleted after the list was loaded.',
        canRetry: false,
        otherActions: [startOver],
      }
  }
  if (error.field === 'cursor') {
    return {
      title: 'This part of the list is out of date',
      description: 'The mail server has replaced the folder since the list was loaded.',
      canRetry: false,
      otherActions: [startOver],
    }
  }
  return { title: props.title, description: error.message, canRetry: true, otherActions: [] }
})
</script>

<template>
  <LoadFailure
    v-bind="failure"
    :is-retrying="isRetrying"
    @retry="emit('retry')"
  />
</template>
