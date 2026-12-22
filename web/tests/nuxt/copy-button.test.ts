import { renderSuspended } from '@nuxt/test-utils/runtime'
import { screen } from '@testing-library/vue'
import userEvent from '@testing-library/user-event'
import { afterEach, expect, it, vi } from 'vitest'
import { CopyButton } from '#components'

/** Replaces the browser's clipboard. A page over plain HTTP has none. */
function stubClipboard(clipboard: Pick<Clipboard, 'writeText'> | undefined): void {
  Object.defineProperty(navigator, 'clipboard', { value: clipboard, configurable: true })
}

afterEach(() => {
  Reflect.deleteProperty(navigator, 'clipboard')
})

it('copies the value and confirms it', async () => {
  const writeText = vi.fn<Clipboard['writeText']>().mockResolvedValue()
  stubClipboard({ writeText })
  await renderSuspended(CopyButton, { props: { value: '493817', name: 'OTP' } })

  await userEvent.click(screen.getByRole('button', { name: 'Copy OTP' }))

  expect(writeText).toHaveBeenCalledWith('493817')
  expect(await screen.findByRole('status')).toHaveTextContent('The OTP is copied.')
})

it('says that copying failed when the browser has no clipboard for the page', async () => {
  stubClipboard(undefined)
  await renderSuspended(CopyButton, { props: { value: '493817', name: 'OTP' } })

  await userEvent.click(screen.getByRole('button', { name: 'Copy OTP' }))

  expect(await screen.findByRole('button', { name: 'Couldn\'t copy OTP' })).toBeVisible()
  expect(screen.getByRole('status')).toHaveTextContent('Select the OTP and copy it by hand.')
})
