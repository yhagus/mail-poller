import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen, waitFor } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { ConfirmDialog } from '#components'

const action = vi.fn<() => Promise<void>>()

async function openDialog() {
  action.mockReset()
  const onUpdateOpen = vi.fn<(open: boolean) => void>()
  const { rerender } = await renderSuspended(ConfirmDialog, {
    props: {
      'open': true,
      'title': 'Remove orders?',
      'description': 'Clients lose access to it.',
      'confirmLabel': 'Remove Mailbox',
      action,
      'onUpdate:open': onUpdateOpen,
    },
  })
  return { onUpdateOpen, rerender }
}

it('runs the action only when confirmed, then closes', async () => {
  const { onUpdateOpen } = await openDialog()
  action.mockResolvedValue()

  await userEvent.click(await screen.findByRole('button', { name: 'Remove Mailbox' }))

  expect(action).toHaveBeenCalledOnce()
  await waitFor(() => expect(onUpdateOpen).toHaveBeenCalledWith(false))
})

it('leaves everything as it is when canceled', async () => {
  const { onUpdateOpen } = await openDialog()

  await userEvent.click(await screen.findByRole('button', { name: 'Cancel' }))

  expect(onUpdateOpen).toHaveBeenCalledWith(false)
  expect(action).not.toHaveBeenCalled()
})

it('stays open and says why the action failed', async () => {
  const { onUpdateOpen } = await openDialog()
  action.mockRejectedValue(new ApiError({ code: 'internal_error', message: 'It did not work.' }))

  await userEvent.click(await screen.findByRole('button', { name: 'Remove Mailbox' }))

  expect(await screen.findByRole('alert')).toHaveTextContent('It did not work.')
  expect(onUpdateOpen).not.toHaveBeenCalled()
})

it('forgets the failure when it is opened again', async () => {
  const { rerender } = await openDialog()
  action.mockRejectedValue(new ApiError({ code: 'internal_error', message: 'It did not work.' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Remove Mailbox' }))
  await screen.findByRole('alert')

  await rerender({ open: false })
  await rerender({ open: true })

  await screen.findByRole('button', { name: 'Remove Mailbox' })
  expect(screen.queryByRole('alert')).toBeNull()
})
