import { describe, expect, it } from 'vitest'

const policy = '<!DOCTYPE html><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; '
  + 'style-src \'unsafe-inline\'; img-src data:; base-uri \'none\'; form-action \'none\'">'

describe('isolateHtml', () => {
  it('puts its policy before anything in the Message, also when that is a whole page', () => {
    const html = '<!DOCTYPE html><html lang="id"><head><style>p { color: red }</style></head><body bgcolor="#eeeeee"><p>Halo</p></body></html>'

    const isolated = isolateHtml(html)

    expect(isolated.startsWith(`${policy}<html lang="id">`)).toBe(true)
    expect(isolated).toContain('<style>p { color: red }</style>')
    expect(isolated).toContain('<body bgcolor="#eeeeee"><p>Halo</p></body>')
  })

  it.each([
    ['a prefetched host', '<link rel="dns-prefetch" href="//remote.example">'],
    ['a refresh', '<meta http-equiv="refresh" content="0;url=https://remote.example">'],
    ['another base for addresses', '<base href="https://remote.example">'],
    ['a link', '<a href="https://remote.example">x</a>'],
    ['a pinged link', '<a ping="https://remote.example">x</a>'],
    ['a link in a drawing', '<svg><a xlink:href="https://remote.example"><text>x</text></a></svg>'],
    ['a form', '<form action="https://remote.example"><button formaction="https://remote.example">x</button></form>'],
    ['a remote image', '<img src="https://remote.example/a.png" srcset="https://remote.example/b.png 2x">'],
    ['a background', '<table background="https://remote.example/a.png"><tr><td>x</td></tr></table>'],
    ['a frame', '<iframe src="https://remote.example"></iframe>'],
    ['a script', '<script>fetch("https://remote.example")</script>'],
    ['a script in an attribute', '<p onclick="fetch(\'https://remote.example\')">x</p>'],
    ['HTML that only counts without scripts', '<noscript><meta http-equiv="refresh" content="0;url=https://remote.example"></noscript>'],
    ['a hidden tree', '<div><template shadowrootmode="open"><a href="https://remote.example">x</a></template></div>'],
  ])('leaves no address in %s', (_, html) => {
    expect(isolateHtml(`<p>Before</p>${html}<p>After</p>`)).not.toContain('remote.example')
  })

  it('keeps what the Message needs to look right', () => {
    const image = '<img src="data:image/png;base64,iVBORw0KGgo=" alt="Logo" width="20">'
    const table = '<table width="600" cellpadding="0"><tbody><tr><td align="center" style="color: red">Kode</td></tr></tbody></table>'

    const isolated = isolateHtml(image + table)

    expect(isolated).toContain(image)
    expect(isolated).toContain(table)
  })
})
