/**
 * Submits a form to the API and keeps the error to show on it. `fields` are the names
 * the API uses for the fields on the form. `send` makes the request.
 *
 * `submit` returns whether it worked. `clearError` is for forms that can be opened again.
 */
export function useFormSubmit<Field extends string>(fields: readonly Field[], send: () => Promise<void>) {
  const isSubmitting = ref(false)
  const failure = shallowRef<ApiError | null>(null)
  const formError = computed(() => placeFormError(failure.value, fields))

  async function submit(): Promise<boolean> {
    if (isSubmitting.value) return false
    isSubmitting.value = true
    failure.value = null
    try {
      await send()
      return true
    }
    catch (thrown) {
      failure.value = readApiError(thrown)
      return false
    }
    finally {
      isSubmitting.value = false
    }
  }

  function clearError(): void {
    failure.value = null
  }

  return { submit, isSubmitting, formError, clearError }
}
