<script setup lang="ts">
import type { ButtonProps } from '@nuxt/ui'

/** Says that something couldn't be loaded, and offers to try again. */
const props = withDefaults(defineProps<{
  title: string
  description: string
  /** Set it to `false` when trying again can't help. */
  canRetry?: boolean
  isRetrying: boolean
  /** What else helps, such as a link to where the cause can be fixed. */
  otherActions?: ButtonProps[]
}>(), { canRetry: true, otherActions: () => [] })

const emit = defineEmits<{ retry: [] }>()

const actions = computed<ButtonProps[]>(() => {
  const retry: ButtonProps = { label: 'Try again', loading: props.isRetrying, onClick: () => emit('retry') }
  const offered = props.canRetry ? [retry, ...props.otherActions] : props.otherActions
  return offered.map(action => ({ ...action, color: 'neutral', variant: 'outline' }))
})
</script>

<template>
  <UAlert
    role="alert"
    color="error"
    variant="soft"
    icon="i-lucide-circle-alert"
    :title="title"
    :description="description"
    :actions="actions"
    :ui="{ title: 'font-bold wrap-anywhere', description: 'opacity-100' }"
  />
</template>
