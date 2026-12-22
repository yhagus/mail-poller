/**
 * `useFetch` for the management API: `useApiFetch<Page>('/activity')`. It doesn't hold up
 * navigation, so pages show their own loading state. `readApiError` reads its `error`.
 */
export const useApiFetch = createUseFetch(callerOptions => ({
  $fetch: useNuxtApp().$api,
  lazy: true,
  ...callerOptions,
}))
