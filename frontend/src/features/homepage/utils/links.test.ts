import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { mediaSource, parseHref, videoEmbedUrl } from './links.ts'

// The same cases as in modules/site/homepage_layout_test.go: both sides have to
// agree on what is safe.

describe('parseHref', () => {
  it('accepts paths of the portal, anchors and web addresses', () => {
    for (const [href, kind] of [
      ['/', 'internal'],
      ['/courses', 'internal'],
      ['/courses/', 'internal'],
      ['/courses?q=a&category=1#top', 'internal'],
      ['#section-news', 'anchor'],
      ['https://example.edu/a?b=c#d', 'external'],
      ['http://localhost:3000/x', 'external'],
    ] as const) {
      assert.deepEqual(parseHref(href), { kind, href })
    }
  })

  it('refuses everything that could run script or leave unnoticed', () => {
    for (const href of [
      '',
      '//evil.example',
      '/\\evil.example',
      '/..//evil.example',
      '/%2e%2e//evil.example',
      '/a//b',
      '/a\tb',
      '/%zz',
      '#',
      '#a b',
      'courses',
      '?q=1',
      'javascript:alert(1)',
      'JavaScript:alert(1)',
      ' javascript:alert(1)',
      'java\nscript:alert(1)',
      '\u0001javascript:alert(1)',
      'data:text/html,<script>',
      'vbscript:x',
      'mailto:a@example.edu',
      'https:example.edu',
      'https://good.example@evil.example',
      `https://example.edu/${'a'.repeat(500)}`,
    ]) {
      assert.equal(parseHref(href), null, JSON.stringify(href))
    }
  })
})

describe('mediaSource', () => {
  const file = '/api/v1/portal/homepage/media/0b5e1c52-3a4d-4c1e-9f57-0a1b2c3d4e5f'

  it('loads uploads from the API and other images over https', () => {
    assert.equal(mediaSource(`${file}.png`, 'https://api.example.edu'), `https://api.example.edu${file}.png`)
    assert.equal(mediaSource('https://cdn.example.edu/a.jpg', ''), 'https://cdn.example.edu/a.jpg')
  })

  it('refuses everything else', () => {
    for (const url of [
      '',
      `${file}.svg`,
      `${file}.png?x=1`,
      '/api/v1/portal/homepage/media/../x.png',
      'http://cdn.example.edu/a.jpg',
      'data:image/png;base64,AAAA',
      'javascript:alert(1)',
    ]) {
      assert.equal(mediaSource(url, ''), null, url)
    }
  })
})

describe('videoEmbedUrl', () => {
  const tube = 'https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ'
  const vimeo = 'https://player.vimeo.com/video/76979871'

  it('turns every way of sharing a video into its player', () => {
    for (const [url, player] of [
      ['https://www.youtube.com/watch?v=dQw4w9WgXcQ', tube],
      ['http://youtube.com/watch?list=PL1&v=dQw4w9WgXcQ&t=42s', tube],
      ['https://youtu.be/dQw4w9WgXcQ?si=abc', tube],
      ['https://www.youtube.com/embed/dQw4w9WgXcQ?autoplay=1', tube],
      ['https://www.youtube.com/shorts/dQw4w9WgXcQ', tube],
      [tube, tube],
      ['https://vimeo.com/76979871', vimeo],
      ['https://vimeo.com/76979871/abcdef1234', `${vimeo}?h=abcdef1234`],
      [`${vimeo}?h=abcdef1234&autoplay=1`, `${vimeo}?h=abcdef1234`],
    ] as const) {
      assert.equal(videoEmbedUrl(url), player, url)
    }
  })

  it('refuses other hosts and other pages', () => {
    for (const url of [
      '',
      'https://evil.example/embed/dQw4w9WgXcQ',
      'https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ',
      'https://www.youtube.com@evil.example/watch?v=dQw4w9WgXcQ',
      'https://www.youtube.com:8443/watch?v=dQw4w9WgXcQ',
      'https://www.youtube.com/watch?v=short',
      'https://www.youtube.com/redirect?q=https://evil.example',
      'https://vimeo.com/about',
      'javascript:alert(1)',
      'data:text/html,<iframe>',
      'http://127.0.0.1/embed/dQw4w9WgXcQ',
      'http://[::1]/watch?v=dQw4w9WgXcQ',
      '//www.youtube.com/watch?v=dQw4w9WgXcQ',
    ]) {
      assert.equal(videoEmbedUrl(url), null, url)
    }
  })
})
