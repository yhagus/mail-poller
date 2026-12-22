/** How the connection to the mail server is encrypted. */
export type TlsMode = 'implicit' | 'starttls'

export const tlsModeLabels = {
  implicit: 'Implicit TLS',
  starttls: 'STARTTLS',
} satisfies Record<TlsMode, string>

/** A Mailbox as the API returns it, which is without the password. */
export type Mailbox = {
  name: string
  provider: 'imap'
  host: string
  port: number
  tlsMode: TlsMode
  username: string
  /** How the service's last login ended. After `rejected`, only a connection test tries again. */
  loginStatus: 'unknown' | 'ok' | 'rejected'
  createdAt: string
  updatedAt: string
}

export type MailboxList = { mailboxes: Mailbox[] }

/** What the service needs to sign in to a Mailbox. */
export type ConnectionSettings = Pick<Mailbox, 'host' | 'port' | 'tlsMode' | 'username'> & { password: string }

/** The path of a Mailbox, both in the API and in the dashboard. A name can hold characters like "?". */
export function mailboxPath(name: string): string {
  return `/mailboxes/${encodeURIComponent(name)}`
}

export function isSameConnection(one: ConnectionSettings, other: ConnectionSettings): boolean {
  return one.host === other.host
    && one.port === other.port
    && one.tlsMode === other.tlsMode
    && one.username === other.username
    && one.password === other.password
}

/** Says in plain words why the service couldn't sign in to a Mailbox, and what to check. */
export function explainConnectionFailure({ code, message, details }: ApiError): { title: string, advice: string } {
  switch (code === 'mailbox_unreachable' ? details.reason : code) {
    case 'network':
      return {
        title: 'The mail server can\'t be reached',
        advice: 'Check the host, port and TLS mode. If they are right, the mail server may be down, or a firewall '
          + 'may block the connection from the service.',
      }
    case 'certificate':
      return {
        title: 'The mail server\'s certificate isn\'t trusted',
        advice: 'Check that the host is the name in the certificate, and that the certificate hasn\'t expired. If it '
          + 'comes from a private certificate authority, the service needs that authority in MAIL_POLLER_CA_FILE.',
      }
    case 'mailbox_login_rejected':
      return {
        title: 'The mail server rejected the login',
        advice: 'Check the username and password. Some mail servers want an app password, or need IMAP to be '
          + 'turned on for the account.',
      }
    case 'mailbox_password_unreadable':
      return {
        title: 'The saved password can\'t be read',
        advice: 'The service\'s encryption key has probably changed. Enter the Mailbox\'s password again.',
      }
  }
  return { title: 'The connection couldn\'t be tested', advice: message }
}
