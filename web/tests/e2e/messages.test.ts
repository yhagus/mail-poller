import { addMailbox } from './add-mailbox'
import { expect, testWithImapServer as test } from './fixtures'

test('an administrator copies the OTP of a Message, and finds another in Junk', async ({ page, context, signIn, imapServer }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await imapServer.deliver('INBOX', [
    'From: Invented Shop <noreply@shop.example>',
    'To: buyer+17@example.com',
    'Subject: Your sign-up code',
    'Content-Type: text/html; charset=utf-8',
    '',
    '<p>Your code is <b>482913</b>.</p><a href="https://shop.example/verify?token=abc">Verify your address</a>',
  ].join('\n'))
  await signIn()
  await addMailbox(page, 'sign-up 100%?', imapServer) // The name has to be encoded in URLs.

  await page.goto('/')
  await page.getByRole('link', { name: 'sign-up 100%?', exact: true }).click()
  await page.getByRole('link', { name: /Your sign-up code/ }).click()

  const message = page.getByRole('region', { name: 'Open Message' })
  await expect(message).toContainText('Your code is 482913.')
  await expect(message).toContainText('https://shop.example/verify?token=abc')
  await message.getByRole('button', { name: 'Copy OTP' }).click()
  await expect(message.getByText('The OTP is copied.')).toBeAttached()
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('482913')

  await imapServer.deliver('Junk', 'From: noreply@shop.example\nSubject: Your second code\n\nKode 571204\n')
  await page.getByRole('button', { name: 'Refresh' }).click()
  await page.getByRole('link', { name: 'Junk' }).click()
  await page.getByRole('link', { name: /Your second code/ }).click()
  await expect(message).toContainText('571204')

  await page.reload()
  await expect(message).toContainText('571204')
  await page.goBack()
  await page.goBack()
  await expect(message).toContainText('482913')
})
