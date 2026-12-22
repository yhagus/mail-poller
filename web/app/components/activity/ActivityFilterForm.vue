<script setup lang="ts">
import type { FormError } from '~/utils/form-error'

const props = defineProps<{
  filters: ActivityFilters
  errors: FormError<keyof ActivityFilters>['byField']
}>()

const emit = defineEmits<{
  apply: [filters: ActivityFilters]
}>()

// Typed values count only after "Apply", so they are kept apart from the applied ones.
const draft = ref({ ...props.filters })
watch(() => props.filters, (applied) => {
  draft.value = { ...applied }
})

const from = computed({
  get: () => toDateTimeInput(draft.value.from),
  set: (value) => { draft.value.from = fromDateTimeInput(value) },
})
const to = computed({
  get: () => toDateTimeInput(draft.value.to),
  set: (value) => { draft.value.to = fromDateTimeInput(value) },
})
</script>

<template>
  <form
    aria-label="Filters"
    class="grid grid-cols-2 items-start gap-3 md:grid-cols-3 xl:grid-cols-6"
    @submit.prevent="emit('apply', draft)"
  >
    <UFormField
      label="Client"
      :error="errors.client"
    >
      <UInput
        v-model="draft.client"
        placeholder="Name or client ID"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="Mailbox"
      :error="errors.mailbox"
    >
      <UInput
        v-model="draft.mailbox"
        placeholder="Name"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="Action"
      :error="errors.action"
    >
      <UInputMenu
        v-model="draft.action"
        mode="autocomplete"
        :items="knownActions"
        :content="{ hideWhenEmpty: true }"
        placeholder="Any"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="Outcome"
      :error="errors.outcome"
    >
      <UInputMenu
        v-model="draft.outcome"
        mode="autocomplete"
        :items="knownOutcomes"
        :content="{ hideWhenEmpty: true }"
        placeholder="Any"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="From"
      :error="errors.from"
      class="col-span-2 sm:col-span-1"
    >
      <UInput
        v-model="from"
        type="datetime-local"
        class="w-full"
      />
    </UFormField>
    <UFormField
      label="Before"
      :error="errors.to"
      class="col-span-2 sm:col-span-1"
    >
      <UInput
        v-model="to"
        type="datetime-local"
        class="w-full"
      />
    </UFormField>
    <div class="col-span-full flex gap-2">
      <UButton
        type="submit"
        color="neutral"
      >
        Apply filters
      </UButton>
      <slot name="actions" />
    </div>
  </form>
</template>
