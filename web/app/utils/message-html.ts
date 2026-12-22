/**
 * What the HTML of a Message may load: nothing but the styles and images inside it. The
 * last two don't follow from `default-src`.
 */
const framePolicy = 'default-src \'none\'; style-src \'unsafe-inline\'; img-src data:; base-uri \'none\'; form-action \'none\''

/**
 * Elements that a Message doesn't need for reading it. The content of some, such as
 * `noscript` and `svg`, can also turn into other elements when the frame parses the cleaned
 * HTML again, which would bring back what was removed.
 */
const removedElements = [
  'base', 'embed', 'frame', 'frameset', 'iframe', 'input', 'link', 'math', 'meta', 'noembed', 'noframes',
  'noscript', 'object', 'plaintext', 'script', 'select', 'svg', 'template', 'textarea', 'xmp',
].join(',')

/** The attributes that say how something looks. Except in `style`, none can hold an address. */
const keptAttributes = new Set([
  'align', 'alt', 'bgcolor', 'border', 'cellpadding', 'cellspacing', 'class', 'color', 'colspan', 'dir', 'face',
  'height', 'hidden', 'id', 'lang', 'media', 'nowrap', 'rowspan', 'size', 'start', 'style', 'title', 'type',
  'valign', 'width',
])

/**
 * Prepares the HTML of a Message, which an attacker may have written, for the `srcdoc` of
 * a frame with an empty `sandbox`. Never put the result anywhere else.
 *
 * The sandbox stops scripts, forms, popups, refreshes and access to the dashboard. The policy
 * stops everything that would load. Neither stops a clicked link from opening in the frame, or
 * the browser from looking up the hosts of links, so this also takes out all addresses except
 * those in styles.
 */
export function isolateHtml(html: string): string {
  // A document made by a DOMParser is inert: it runs no scripts and loads nothing.
  const { documentElement } = new DOMParser().parseFromString(html, 'text/html')
  for (const element of documentElement.querySelectorAll(removedElements)) element.remove()
  for (const element of [documentElement, ...documentElement.querySelectorAll('*')]) {
    for (const { name, value } of [...element.attributes]) {
      const isInnerImage = name === 'src' && value.startsWith('data:image/')
      if (!keptAttributes.has(name) && !isInnerImage) element.removeAttribute(name)
    }
  }
  // The policy counts from where it stands, so nothing of the Message may come before it.
  return `<!DOCTYPE html><meta http-equiv="Content-Security-Policy" content="${framePolicy}">${documentElement.outerHTML}`
}
