<script setup lang="ts">
/** The name and Mailboxes of a Client. */
const props = defineProps<{
  submitLabel: string
  initialFields: ClientFields
  /** Makes the request. It throws what `$api` throws. */
  save: (fields: ClientFields) => Promise<void>
}>()

const draft = ref({ ...props.initialFields })
const { submit, isSubmitting, formError } = useFormSubmit(['name', 'mailboxes'], () => props.save(draft.value))
</script>

<template>
  <form
    class="space-y-9"
    @submit.prevent="submit"
  >
    <FormFailure
      v-if="formError.general"
      :message="formError.general"
    />
    <UFormField
      label="Name"
      description="Normally the QA engineer who uses it."
      :error="formError.byField.name"
    >
      <UInput
        v-model="draft.name"
        size="lg"
        autocomplete="off"
        autofocus
        required
        class="w-full"
      />
    </UFormField>
    <FormSection
      title="Mailboxes"
      description="The Client can Poll only the ones you choose."
    >
      <ClientMailboxPicker
        v-model="draft.mailboxes"
        :error="formError.byField.mailboxes"
      />
    </FormSection>
    <div class="flex flex-wrap gap-3">
      <UButton
        type="submit"
        size="xl"
        :loading="isSubmitting"
      >
        {{ submitLabel }}
      </UButton>
      <UButton
        to="/clients"
        size="xl"
        color="neutral"
        variant="ghost"
      >
        Cancel
      </UButton>
    </div>
  </form>
</template>
