const unauthorizedStatus = 401

/**
 * Provides `$api`, which sends requests to the management API: `$api('/activity')`.
 * Failures are thrown; `readApiError` reads them. When the session has ended, the
 * administrator goes to the sign-in page, and from there back to the open page.
 */
export default defineNuxtPlugin((nuxtApp) => {
  const session = useSession()
  const { currentRoute } = useRouter()

  const api = $fetch.create({
    baseURL: '/api/v1/admin',
    // By default a failed read is sent again. That would double the wait for a slow mail
    // server and the entries in the Activity log.
    retry: false,
    // `useApiFetch` wraps errors and keeps only the innermost cause. Without this, that
    // would be the browser's own network error, which `readApiError` can't tell from a bug.
    onRequestError() {
      throw unreachableError()
    },
    async onResponseError({ response }) {
      if (response.status !== unauthorizedStatus) return
      session.markEnded()
      // Another request may have led there already.
      if (currentRoute.value.path === signInPath) return
      const openPage = currentRoute.value.fullPath
      await nuxtApp.runWithContext(() => navigateTo(signInLocation(openPage)))
    },
  })
  return { provide: { api } }
})
