<script setup lang="ts">
/** Asks for the name and Mailboxes of a Client, and closes once `save` has worked. */
const props = defineProps<{
  title: string
  submitLabel: string
  /** What the form starts with each time it opens. */
  initialFields: ClientFields
  /** Makes the request. It throws what `$api` throws. */
  save: (fields: ClientFields) => Promise<void>
}>()

const isOpen = defineModel<boolean>('open', { required: true })

const formId = useId()
const draft = ref({ ...props.initialFields })
const { submit, isSubmitting, formError, clearError } = useFormSubmit(
  ['name', 'mailboxes'],
  () => props.save(draft.value),
)

watch(isOpen, () => {
  draft.value = { ...props.initialFields }
  clearError()
})

async function handleSubmit() {
  const isSaved = await submit()
  if (isSaved) isOpen.value = false
}
</script>

<template>
  <UModal
    v-model:open="isOpen"
    :title="title"
    :dismissible="!isSubmitting"
    :close="!isSubmitting"
    :ui="{ footer: 'justify-end' }"
  >
    <template #body>
      <form
        :id="formId"
        class="space-y-4"
        @submit.prevent="handleSubmit"
      >
        <UAlert
          v-if="formError.general"
          role="alert"
          color="error"
          variant="subtle"
          icon="i-lucide-circle-alert"
          :title="formError.general"
        />
        <UFormField
          label="Name"
          description="Normally the QA engineer who uses it."
          :error="formError.byField.name"
        >
          <UInput
            v-model="draft.name"
            autocomplete="off"
            autofocus
            required
            class="w-full"
          />
        </UFormField>
        <ClientMailboxPicker
          v-model="draft.mailboxes"
          :error="formError.byField.mailboxes"
        />
      </form>
    </template>
    <template #footer="{ close }">
      <UButton
        color="neutral"
        variant="outline"
        :disabled="isSubmitting"
        @click="close"
      >
        Cancel
      </UButton>
      <UButton
        type="submit"
        :form="formId"
        :loading="isSubmitting"
      >
        {{ submitLabel }}
      </UButton>
    </template>
  </UModal>
</template>
