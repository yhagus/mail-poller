// These change the order in which text is shown. With them "moc.elpmaxe" can look like
// "example.com", and a file called "fdp.exe" like "exe.pdf".
const directionMarks = /[\u202A-\u202E\u2066-\u2069]/g

/** Shows characters that would turn text around as "[U+202E]", so that they can't disguise anything. */
export function revealDirectionMarks(text: string): string {
  return text.replace(directionMarks, mark => `[U+${mark.charCodeAt(0).toString(16).toUpperCase()}]`)
}

/** A URL in three parts, because its host is the part that tells who gets the request. */
export type ReadableUrl = { beforeHost: string, host: string, afterHost: string }

/**
 * Writes a URL the way a browser reads it. That shows the real host in "https://evil.example\@shop.example",
 * and gives letters of other alphabets in a host, which can look like Latin ones, as "xn--".
 */
export function readableUrl(url: string): ReadableUrl {
  const address = URL.canParse(url) ? new URL(url).href : ''
  const parts = /^(?<beforeHost>https?:\/\/(?:[^/]*@)?)(?<host>[^/]+)(?<afterHost>.*)$/.exec(address)?.groups
  // No browser can open it either.
  if (!parts) return { beforeHost: '', host: '', afterHost: revealDirectionMarks(url) }
  const { beforeHost = '', host = '', afterHost = '' } = parts
  return { beforeHost, host, afterHost }
}
