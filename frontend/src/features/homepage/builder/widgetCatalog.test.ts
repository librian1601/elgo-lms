import assert from 'node:assert/strict'
import { describe, it } from 'node:test'
import { enMessages } from '../../../core/i18n/locales/en.ts'
import { idMessages } from '../../../core/i18n/locales/id.ts'
import type { TranslationKey } from '../../../core/i18n/locales/id.ts'
import type { HomepageStats, WidgetType } from '../types.ts'
import {
  CUSTOM_WIDGETS,
  LIVE_WIDGETS,
  WIDGET_ICONS,
  createWidget,
  isWidgetBlank,
  widgetName,
} from './widgetCatalog.ts'

const ALL: readonly WidgetType[] = [...LIVE_WIDGETS, ...CUSTOM_WIDGETS]
const STATS: HomepageStats = { courses: 0, students: 0, instructors: 0, categories: 0 }
const inIndonesian = (key: TranslationKey): string => idMessages[key]
const inEnglish = (key: TranslationKey): string => enMessages[key]

describe('widget catalog', () => {
  it('offers each known type once', () => {
    assert.equal(LIVE_WIDGETS.length, 5)
    assert.equal(CUSTOM_WIDGETS.length, 6)
    assert.deepEqual(new Set(ALL), new Set(Object.keys(WIDGET_ICONS)))
  })

  it('names and describes each type in both languages', () => {
    for (const type of ALL) {
      for (const t of [inIndonesian, inEnglish]) {
        assert.ok(t(`homepage.widget.${type}`), type)
        assert.ok(t(`homepage.widget.${type}.desc`), type)
      }
    }
  })

  it('starts live widgets ready to use, and custom ones empty', () => {
    for (const type of LIVE_WIDGETS) {
      assert.equal(isWidgetBlank(createWidget(type, inEnglish), STATS), false, type)
    }
    for (const type of CUSTOM_WIDGETS.filter((name) => name !== 'spacer_divider')) {
      const widget = createWidget(type, inEnglish)
      assert.equal(isWidgetBlank(widget, STATS), true, type)
      assert.equal(widgetName(widget, inEnglish), enMessages[`homepage.widget.${type}`])
    }
  })

  it('takes the first texts from the language in use', () => {
    const [hero, other] = [inIndonesian, inEnglish].map((t) => createWidget('hero_banner', t))
    assert.notDeepEqual(hero?.props, other?.props)
    assert.notEqual(hero?.id, other?.id)
  })

  it('calls a widget by its title, and knows when it shows something', () => {
    const video = createWidget('safe_video_embed', inEnglish)
    assert.equal(video.type, 'safe_video_embed')
    if (video.type === 'safe_video_embed') {
      const named = { ...video, props: { ...video.props, title: ' Welcome ' } }
      assert.equal(widgetName(named, inEnglish), 'Safe Video Embed: Welcome')
      assert.equal(isWidgetBlank(named, STATS), true)
      const playable = {
        ...named,
        props: { ...named.props, embed_url: 'https://youtu.be/dQw4w9WgXcQ' },
      }
      assert.equal(isWidgetBlank(playable, STATS), false)
    }
  })

  it('shows no statistics when the server sent none', () => {
    assert.equal(isWidgetBlank(createWidget('institution_stats', inEnglish), {}), true)
  })
})
