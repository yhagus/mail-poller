<script setup lang="ts">
const props = defineProps<{
  /** The Mailbox to edit, or `null` to add one. */
  mailbox: Mailbox | null
}>()

const emit = defineEmits<{
  saved: []
  cancel: []
}>()

const { $api } = useNuxtApp()

const name = ref(props.mailbox?.name ?? '')
// An emptied port field holds an empty string.
const connection = ref<Omit<ConnectionSettings, 'port'> & { port: number | string }>({
  host: props.mailbox?.host ?? '',
  port: props.mailbox?.port ?? 993,
  tlsMode: props.mailbox?.tlsMode ?? 'implicit',
  username: props.mailbox?.username ?? '',
  password: '', // Also for a saved Mailbox, because the API never returns the password.
})
// Without a port this sends 0, which the API refuses with a message about the field.
const settings = computed<ConnectionSettings>(() => ({ ...connection.value, port: Number(connection.value.port) }))
const initialSettings = settings.value

const tlsModes = [
  { value: 'implicit', label: tlsModeLabels.implicit, description: 'Encrypted from the start, usually port 993.' },
  { value: 'starttls', label: tlsModeLabels.starttls, description: 'Encrypted before signing in, usually port 143.' },
] satisfies { value: TlsMode, label: string, description: string }[]

const settingNames = ['host', 'port', 'tlsMode', 'username', 'password'] as const

const { submit: save, isSubmitting: isSaving, formError: saveError, clearError: clearSaveError } = useFormSubmit(
  ['name', ...settingNames],
  async () => {
    const { password, ...otherSettings } = settings.value
    const newPassword = password === '' ? {} : { password }
    const body = { name: name.value, ...otherSettings, ...newPassword }
    if (props.mailbox) await $api(mailboxPath(props.mailbox.name), { method: 'PATCH', body })
    else await $api('/mailboxes', { method: 'POST', body })
  },
)

const { test, isTesting, result: testResult } = useConnectionTest(settings, async () => {
  if (!props.mailbox) return testSettings()
  if (isSameConnection(settings.value, initialSettings)) return testSavedMailbox(props.mailbox)
  if (settings.value.password !== '') return testSettings()
  throw new ApiError({
    code: 'invalid_request',
    message: 'Enter the password to test changed settings. The saved one is only used with the saved settings.',
    details: { field: 'password' },
  })
})

async function testSettings(): Promise<void> {
  await $api('/connection-test', { method: 'POST', body: settings.value })
}

async function testSavedMailbox(mailbox: Mailbox): Promise<void> {
  try {
    await $api(`${mailboxPath(mailbox.name)}/connection-test`, { method: 'POST' })
  }
  finally {
    refreshMailboxList() // The test may have changed the login status.
  }
}

const testError = computed(() => placeFormError(testResult.value?.error ?? null, settingNames))
const fieldErrors = computed(() => ({ ...saveError.value.byField, ...testError.value.byField }))

async function handleTest() {
  clearSaveError() // It may be about a setting that has changed since.
  await test()
}

async function handleSave() {
  const isSaved = await save()
  if (!isSaved) return
  refreshMailboxList()
  emit('saved')
}

defineExpose({ isSaving })
</script>

<template>
  <form
    class="space-y-4"
    @submit.prevent="handleSave"
  >
    <UFormField
      label="Name"
      :error="fieldErrors.name"
    >
      <UInput
        v-model="name"
        autofocus
        required
        class="w-full"
      />
    </UFormField>
    <div class="grid gap-4 sm:grid-cols-[1fr_7rem]">
      <UFormField
        label="Host"
        :error="fieldErrors.host"
      >
        <UInput
          v-model="connection.host"
          autocapitalize="none"
          spellcheck="false"
          required
          class="w-full"
        />
      </UFormField>
      <UFormField
        label="Port"
        :error="fieldErrors.port"
      >
        <UInput
          v-model.number="connection.port"
          type="number"
          required
          class="w-full"
        />
      </UFormField>
    </div>
    <UFormField :error="fieldErrors.tlsMode">
      <URadioGroup
        v-model="connection.tlsMode"
        legend="TLS mode"
        :items="tlsModes"
        :ui="{ fieldset: 'grid gap-x-4 sm:grid-cols-2' }"
      />
    </UFormField>
    <div class="grid gap-4 sm:grid-cols-2">
      <UFormField
        label="Username"
        :error="fieldErrors.username"
      >
        <UInput
          v-model="connection.username"
          autocapitalize="none"
          spellcheck="false"
          required
          class="w-full"
        />
      </UFormField>
      <UFormField
        label="Password"
        :help="mailbox ? 'Leave empty to keep the saved password.' : 'It is stored encrypted and never shown again.'"
        :error="fieldErrors.password"
      >
        <UInput
          v-model="connection.password"
          type="password"
          autocomplete="new-password"
          :required="!mailbox"
          class="w-full"
        />
      </UFormField>
    </div>

    <UAlert
      v-if="saveError.general"
      role="alert"
      color="error"
      variant="subtle"
      icon="i-lucide-circle-alert"
      :title="saveError.general"
    />
    <MailboxConnectionResult
      v-if="testResult && !testResult.error?.field"
      :error="testResult.error"
    />
    <div class="flex flex-wrap justify-end gap-2">
      <UButton
        color="neutral"
        variant="outline"
        icon="i-lucide-plug-zap"
        class="mr-auto"
        :loading="isTesting"
        @click="handleTest"
      >
        Test connection
      </UButton>
      <UButton
        color="neutral"
        variant="outline"
        :disabled="isSaving"
        @click="emit('cancel')"
      >
        Cancel
      </UButton>
      <UButton
        type="submit"
        :loading="isSaving"
      >
        Save
      </UButton>
    </div>
  </form>
</template>
