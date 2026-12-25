<script setup lang="ts">
/**
 * Shows the way that the service takes to a Mailbox, and tests it. A failed test tells how
 * far it came, so the settings to look at are the ones of the stop with the red diamond.
 */
const props = defineProps<{
  /** The settings that are on the form right now. */
  settings: ConnectionSettings
  isTesting: boolean
  /** `null` as long as nothing is known about these settings. */
  result: { error: ApiError | null } | null
}>()

const emit = defineEmits<{ test: [] }>()

const failure = computed(() => props.result?.error ? explainConnectionFailure(props.result.error) : null)
const failedStop = computed(() => props.result?.error ? findFailedStop(props.result.error) : null)

const stops = computed(() => {
  const { host, port, username } = props.settings
  return [
    { label: 'Reach the mail server', detail: host ? `${host}, port ${port || '?'}` : 'Needs a host' },
    { label: 'Trust its certificate', detail: host ? `${certificateClaims[stateOf(1)]} ${host}` : 'Needs a host' },
    { label: 'Sign in', detail: username || 'Needs a username' },
  ].map((stop, index) => ({ ...stop, state: stateOf(index) }))
})

const certificateClaims = {
  open: 'Must be valid for',
  running: 'Must be valid for',
  passed: 'Valid for',
  failed: 'Not trusted for',
} satisfies Record<StopState, string>

type StopState = 'open' | 'running' | 'passed' | 'failed'

function stateOf(stop: number): StopState {
  if (props.isTesting) return 'running'
  if (!props.result) return 'open'
  if (!props.result.error) return 'passed'
  if (failedStop.value === null) return 'open'
  if (stop === failedStop.value) return 'failed'
  return stop < failedStop.value ? 'passed' : 'open'
}

/** The stop where the test ended, or `null` when the error isn't about one of them. */
function findFailedStop({ code, details }: ApiError): number | null {
  if (code === 'mailbox_login_rejected') return 2
  if (code !== 'mailbox_unreachable') return null
  if (details.stage === 'login') return 2
  return details.reason === 'certificate' ? 1 : 0
}

const marks = {
  open: 'size-4 rounded-full border-2 border-white/50',
  running: 'size-4 rounded-full border-2 border-white bg-white/30 motion-safe:animate-pulse',
  passed: 'size-5 rounded-full bg-white',
  failed: 'size-4 rotate-45 rounded-xs bg-booked-500 ring ring-white/70',
} satisfies Record<StopState, string>

const stateNames = {
  open: 'Not tested',
  running: 'Testing',
  passed: 'Works',
  failed: 'Failed',
} satisfies Record<StopState, string>

// The form can be longer than the screen, and then the result starts outside of it.
const outcome = useTemplateRef('outcome')
watch(() => props.result, (result) => {
  if (result) outcome.value?.scrollIntoView({ block: 'nearest' })
}, { flush: 'post' })
</script>

<template>
  <section
    aria-labelledby="connection-check"
    class="dark pitch space-y-5 rounded-2xl bg-pitch-900 p-5"
  >
    <div class="space-y-1">
      <h2
        id="connection-check"
        class="wide text-lg leading-tight"
      >
        How the service gets in
      </h2>
      <p class="text-xs text-muted">
        It only reads. No Message is changed, moved or marked as read.
      </p>
    </div>

    <ol>
      <li
        v-for="(stop, index) in stops"
        :key="stop.label"
        class="relative flex gap-4 pb-6 last:pb-0"
      >
        <!-- The way to the next stop. It is solid as far as the test came. -->
        <span
          v-if="index < stops.length - 1"
          aria-hidden="true"
          class="absolute start-[0.8125rem] top-3.5 h-full w-0.5"
          :class="stop.state === 'passed' ? 'bg-white' : 'bg-white/25'"
        />
        <span class="relative flex size-7 shrink-0 items-center justify-center">
          <span
            aria-hidden="true"
            :class="[marks[stop.state], { 'bg-pitch-900': stop.state === 'open' }]"
          />
        </span>
        <div class="min-w-0 pt-0.5">
          <p class="text-sm font-semibold">
            {{ stop.label }}<span class="sr-only">: {{ stateNames[stop.state] }}</span>
          </p>
          <p class="text-xs text-muted wrap-anywhere">
            {{ stop.detail }}
          </p>
        </div>
      </li>
    </ol>

    <div
      ref="outcome"
      class="scroll-my-4"
    >
      <!-- An error about a field is shown next to that field. -->
      <template v-if="result && !result.error?.field">
        <div
          v-if="failure"
          role="alert"
          class="space-y-1 rounded-lg bg-booked-800 text-white p-3.5 text-sm"
        >
          <p class="font-bold">
            {{ failure.title }}
          </p>
          <p>{{ failure.advice }}</p>
        </div>
        <div
          v-else
          role="status"
          class="text-sm"
        >
          <p class="wide text-lg">
            The connection works
          </p>
          <p class="text-muted">
            The mail server accepted the login.
          </p>
        </div>
      </template>
    </div>

    <UButton
      size="lg"
      block
      icon="i-lucide-plug-zap"
      :loading="isTesting"
      @click="emit('test')"
    >
      Test connection
    </UButton>
  </section>
</template>
