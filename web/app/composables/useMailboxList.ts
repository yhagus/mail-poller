const listKey = 'mailboxes'

/** The Mailboxes with their login status. Every component that uses this shares one list. */
export function useMailboxList() {
  return useApiFetch<MailboxList>('/mailboxes', { key: listKey })
}

/** Loads the list again wherever it is shown, also when the caller isn't on screen any more. */
export function refreshMailboxList(): Promise<void> {
  return refreshNuxtData(listKey)
}
