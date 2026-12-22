<script setup lang="ts">
const props = defineProps<{
  /** Why the connection test failed, or `null` when it worked. */
  error: ApiError | null
}>()

// The form can be longer than the screen, and then the result starts outside of it.
const result = useTemplateRef('result')
onMounted(() => result.value?.scrollIntoView({ block: 'nearest' }))

const failure = computed(() => props.error && explainConnectionFailure(props.error))
</script>

<template>
  <div
    ref="result"
    class="scroll-my-4"
  >
    <UAlert
      v-if="failure"
      role="alert"
      color="error"
      variant="subtle"
      icon="i-lucide-circle-x"
      :title="failure.title"
      :description="failure.advice"
    />
    <UAlert
      v-else
      role="status"
      color="success"
      variant="subtle"
      icon="i-lucide-circle-check"
      title="The connection works"
      description="The mail server accepted the login."
      :ui="{ title: 'text-highlighted', description: 'text-default' }"
    />
  </div>
</template>
