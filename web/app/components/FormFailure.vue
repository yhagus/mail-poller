<script setup lang="ts">
/** Says why a form couldn't be sent, when that is about none of its fields. It goes on top of the form. */
defineProps<{ message: string }>()

// The form can be longer than the screen, and its button is at the other end.
const failure = useTemplateRef('failure')
onMounted(() => failure.value?.scrollIntoView({ block: 'nearest' }))
</script>

<template>
  <div
    ref="failure"
    class="scroll-my-4"
  >
    <UAlert
      role="alert"
      color="error"
      variant="subtle"
      icon="i-lucide-circle-alert"
      :title="message"
    />
  </div>
</template>
