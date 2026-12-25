import type { AsyncData, NuxtError } from '#app'

type ClientList = { clients: ManagedClient[] }

/** The Clients. Every component that uses this shares one list. */
export function useClientList(): AsyncData<ClientList | undefined, NuxtError<unknown> | undefined> {
  return useApiFetch<ClientList>('/clients', { key: 'clients' })
}
