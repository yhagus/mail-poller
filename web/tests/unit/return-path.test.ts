import { describe, expect, it } from 'vitest'
import { readReturnPath, signInLocation } from '~/utils/return-path'

describe('the page to return to after signing in', () => {
  it('keeps the address of the page that was open', () => {
    const { query } = signInLocation('/activity?action=sign_in&client=qa%20bot')

    expect(readReturnPath(query.return)).toBe('/activity?action=sign_in&client=qa%20bot')
  })

  it.each([
    'https://evil.example/activity',
    '//evil.example/activity',
    '/\\evil.example/activity',
    '/\t/evil.example/activity',
    '/.//evil.example/activity',
    'javascript:alert(1)',
  ])('refuses %j, which leads out of the app', (address) => {
    expect(readReturnPath(address)).toBe('/')
  })

  it.each([undefined, null, '', 'activity', ['/clients', '/activity']])('goes to the start page for %j', (value) => {
    expect(readReturnPath(value)).toBe('/')
  })

  it('never returns to the sign-in page', () => {
    expect(readReturnPath('/sign-in?return=/activity')).toBe('/')
  })
})
