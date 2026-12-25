<script setup lang="ts">
/** Adds or edits a Mailbox. Its connection can be tested before anything is saved. */
const props = defineProps<{
  /** The Mailbox to edit, or `null` to add one. */
  mailbox: Mailbox | null
}>()

const emit = defineEmits<{ saved: [name: string] }>()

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

// A server that uses the usual port of one mode uses that of the other one too.
function chooseTlsMode(mode: TlsMode) {
  if (connection.value.port === usualPorts[connection.value.tlsMode]) connection.value.port = usualPorts[mode]
  connection.value.tlsMode = mode
}

// Whoever opens a Mailbox with a rejected login is here for its password.
const isPasswordFirst = props.mailbox?.loginStatus === 'rejected'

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
  emit('saved', name.value)
}
</script>

<template>
  <form
    class="grid items-start gap-x-10 gap-y-8 lg:grid-cols-[minmax(0,36rem)_minmax(0,23rem)]"
    @submit.prevent="handleSave"
  >
    <div class="space-y-9">
      <FormFailure
        v-if="saveError.general"
        :message="saveError.general"
      />
      <UFormField
        label="Name"
        description="Tests use it in the address of the API."
        :error="fieldErrors.name"
      >
        <UInput
          v-model="name"
          size="lg"
          autocomplete="off"
          :autofocus="!isPasswordFirst"
          required
          class="w-full"
        />
      </UFormField>

      <FormSection
        title="Incoming mail server (IMAP)"
        description="Mail Poller only reads incoming mail. Use your provider’s IMAP settings."
      >
        <div class="grid gap-4 sm:grid-cols-[1fr_7rem]">
          <UFormField
            label="Host"
            :error="fieldErrors.host"
          >
            <UInput
              v-model="connection.host"
              size="lg"
              autocapitalize="none"
              spellcheck="false"
              placeholder="imap.example.com"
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
              size="lg"
              type="number"
              required
              class="w-full"
            />
          </UFormField>
        </div>
        <p
          v-if="[25, 465, 587].includes(settings.port)"
          role="status"
          class="text-sm text-warning"
        >
          Port {{ settings.port }} is usually for sending mail over SMTP.
          For IMAP with {{ tlsModeLabels[settings.tlsMode] }}, the usual port is {{ usualPorts[settings.tlsMode] }}.
        </p>
        <UFormField :error="fieldErrors.tlsMode">
          <URadioGroup
            :model-value="connection.tlsMode"
            legend="TLS mode"
            variant="card"
            :items="tlsModes"
            :ui="{
              fieldset: 'grid gap-3 sm:grid-cols-2',
              legend: 'mb-1 text-sm font-semibold text-highlighted',
              item: 'bg-default',
            }"
            @update:model-value="chooseTlsMode"
          />
        </UFormField>
      </FormSection>

      <FormSection title="Login">
        <div class="grid gap-4 sm:grid-cols-2">
          <UFormField
            label="Username"
            :error="fieldErrors.username"
          >
            <UInput
              v-model="connection.username"
              size="lg"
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
              size="lg"
              type="password"
              autocomplete="new-password"
              :autofocus="isPasswordFirst"
              :required="!mailbox"
              class="w-full"
            />
          </UFormField>
        </div>
      </FormSection>
    </div>

    <MailboxConnectionCheck
      class="lg:sticky lg:top-6 lg:row-span-2"
      :settings="settings"
      :is-testing="isTesting"
      :result="testResult"
      @test="handleTest"
    />

    <div class="flex flex-wrap gap-3">
      <UButton
        type="submit"
        size="xl"
        :loading="isSaving"
      >
        {{ mailbox ? 'Save changes' : 'Add Mailbox' }}
      </UButton>
      <UButton
        :to="mailbox ? mailboxPath(mailbox.name) : '/mailboxes'"
        size="xl"
        color="neutral"
        variant="ghost"
      >
        Cancel
      </UButton>
    </div>
  </form>
</template>
