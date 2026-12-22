type FinishedTest = {
  settings: ConnectionSettings
  /** `null` when the connection worked. */
  error: ApiError | null
}

type ConnectionTest = {
  test: () => Promise<void>
  isTesting: Readonly<Ref<boolean>>
  /** `null` as long as nothing is known about the settings that are on the form right now. */
  result: Readonly<Ref<FinishedTest | null>>
}

/** Tests the connection with the settings on a form. `send` makes the request. */
export function useConnectionTest(
  settings: Readonly<Ref<ConnectionSettings>>,
  send: () => Promise<void>,
): ConnectionTest {
  const isTesting = ref(false)
  const lastTest = shallowRef<FinishedTest | null>(null)
  // The settings can change after a test, and also while it runs.
  const result = computed(() =>
    lastTest.value && isSameConnection(lastTest.value.settings, settings.value) ? lastTest.value : null,
  )

  async function test(): Promise<void> {
    const testedSettings = { ...settings.value }
    isTesting.value = true
    lastTest.value = null
    try {
      await send()
      lastTest.value = { settings: testedSettings, error: null }
    }
    catch (thrown) {
      lastTest.value = { settings: testedSettings, error: readApiError(thrown) }
    }
    finally {
      isTesting.value = false
    }
  }

  return { test, isTesting, result }
}
