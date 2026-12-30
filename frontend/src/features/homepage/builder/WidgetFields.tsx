import { RichTextEditor } from '../../../components/editor/RichTextEditor.tsx'
import { Checkbox, Select, Textarea } from '../../../components/ui/index.ts'
import type { SelectOption } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import type { TranslationKey } from '../../../core/i18n/index.ts'
import type { HomepageFeatureIcon, HomepageWidget, WidgetProps, WidgetType } from '../types.ts'
import { videoEmbedUrl } from '../utils/links.ts'
import { CountField, ItemList, LinkField, MediaField, TextField } from './fields.tsx'
import type { FieldProblems } from './layoutEdits.ts'
import {
  EMPTY_FEATURE,
  EMPTY_QUESTION,
  MAX_FEATURE_CARDS,
  MAX_QUESTIONS,
} from './widgetCatalog.ts'

const MAX = {
  label: 60,
  eyebrow: 80,
  card: 120,
  heading: 160,
  short: 200,
  caption: 300,
  lead: 400,
  answer: 2000,
  address: 500,
} as const

const ICONS = [
  'award',
  'book-open',
  'calendar',
  'chart',
  'clipboard-list',
  'globe',
  'graduation-cap',
  'library',
  'message',
  'monitor',
  'shield',
  'timer',
  'users',
] as const satisfies readonly HomepageFeatureIcon[]

interface FieldsProps<T extends WidgetType> {
  readonly props: WidgetProps<T>
  readonly problems: FieldProblems
  readonly onChange: (patch: Partial<WidgetProps<T>>) => void
}

interface ChoiceFieldProps<V extends string> {
  readonly label: string
  readonly value: V
  readonly choices: Readonly<Record<V, TranslationKey>>
  readonly error?: string
  readonly onChange: (value: V) => void
}

/** A choice of a few fixed values. */
function ChoiceField<V extends string>({
  label,
  value,
  choices,
  error,
  onChange,
}: ChoiceFieldProps<V>) {
  const { t } = useI18n()
  const isChoice = (text: string): text is V => Object.hasOwn(choices, text)
  const options: SelectOption[] = []
  for (const choice in choices) {
    options.push({ value: choice, label: t(choices[choice]) })
  }
  return (
    <Select
      label={label}
      value={value}
      error={error}
      options={options}
      onChange={(event) => {
        if (isChoice(event.target.value)) {
          onChange(event.target.value)
        }
      }}
    />
  )
}

function HeroFields({ props, problems, onChange }: FieldsProps<'hero_banner'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Textarea
        label={t('homepage.field.subtitle')}
        value={props.subtitle}
        maxLength={MAX.lead}
        rows={3}
        error={problems['subtitle']}
        onChange={(event) => onChange({ subtitle: event.target.value })}
      />
      <TextField
        label={t('homepage.field.eyebrow')}
        value={props.eyebrow}
        maxLength={MAX.eyebrow}
        error={problems['eyebrow']}
        onChange={(eyebrow) => onChange({ eyebrow })}
      />
      <ChoiceField
        label={t('homepage.field.alignment')}
        value={props.alignment}
        choices={{
          left: 'homepage.field.alignment.left',
          center: 'homepage.field.alignment.center',
          split: 'homepage.field.alignment.split',
        }}
        error={problems['alignment']}
        onChange={(alignment) => onChange({ alignment })}
      />
      <TextField
        label={t('homepage.field.primaryLabel')}
        value={props.primary_cta_label}
        maxLength={MAX.label}
        error={problems['primary_cta_label']}
        onChange={(primary_cta_label) => onChange({ primary_cta_label })}
      />
      <LinkField
        label={t('homepage.field.primaryHref')}
        hint={t('homepage.field.hrefHint')}
        value={props.primary_cta_href}
        error={problems['primary_cta_href']}
        onChange={(primary_cta_href) => onChange({ primary_cta_href })}
      />
      <TextField
        label={t('homepage.field.secondaryLabel')}
        value={props.secondary_cta_label}
        maxLength={MAX.label}
        error={problems['secondary_cta_label']}
        onChange={(secondary_cta_label) => onChange({ secondary_cta_label })}
      />
      <LinkField
        label={t('homepage.field.secondaryHref')}
        value={props.secondary_cta_href}
        error={problems['secondary_cta_href']}
        onChange={(secondary_cta_href) => onChange({ secondary_cta_href })}
      />
      <Checkbox
        label={t('homepage.field.showSearch')}
        checked={props.show_search}
        onChange={(event) => onChange({ show_search: event.target.checked })}
      />
      <MediaField
        value={props.media_url}
        error={problems['media_url']}
        onChange={(media_url) => onChange({ media_url })}
      />
    </>
  )
}

function CoursesFields({ props, problems, onChange }: FieldsProps<'featured_courses'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Textarea
        label={t('homepage.field.subtitle')}
        value={props.subtitle}
        maxLength={MAX.lead}
        rows={3}
        error={problems['subtitle']}
        onChange={(event) => onChange({ subtitle: event.target.value })}
      />
      <CountField
        label={t('homepage.field.limitCourses')}
        value={props.limit}
        max={12}
        error={problems['limit']}
        onChange={(limit) => onChange({ limit })}
      />
      <Checkbox
        label={t('homepage.field.showCategoryFilter')}
        checked={props.show_category_filter}
        onChange={(event) => onChange({ show_category_filter: event.target.checked })}
      />
      <TextField
        label={t('homepage.field.emptyText')}
        value={props.empty_text}
        maxLength={MAX.short}
        error={problems['empty_text']}
        onChange={(empty_text) => onChange({ empty_text })}
      />
    </>
  )
}

function AnnouncementFields({ props, problems, onChange }: FieldsProps<'portal_announcements'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <CountField
        label={t('homepage.field.limitAnnouncements')}
        value={props.limit}
        max={10}
        error={problems['limit']}
        onChange={(limit) => onChange({ limit })}
      />
      <Checkbox
        label={t('homepage.field.showExcerpt')}
        checked={props.show_excerpt}
        onChange={(event) => onChange({ show_excerpt: event.target.checked })}
      />
    </>
  )
}

function Problem({ text }: { readonly text: string | undefined }) {
  return text === undefined ? null : (
    <p role="alert" className="text-xs text-danger">
      {text}
    </p>
  )
}

function AgendaFields({ props, problems, onChange }: FieldsProps<'academic_agenda_term'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Checkbox
        label={t('homepage.field.showTerm')}
        checked={props.show_term_banner}
        onChange={(event) => onChange({ show_term_banner: event.target.checked })}
      />
      <Checkbox
        label={t('homepage.field.showAgenda')}
        checked={props.show_upcoming_agenda}
        onChange={(event) => onChange({ show_upcoming_agenda: event.target.checked })}
      />
      <Problem text={problems['show_upcoming_agenda']} />
      <CountField
        label={t('homepage.field.limitAgenda')}
        value={props.agenda_limit}
        max={10}
        error={problems['agenda_limit']}
        onChange={(agenda_limit) => onChange({ agenda_limit })}
      />
    </>
  )
}

function StatsFields({ props, problems, onChange }: FieldsProps<'institution_stats'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Checkbox
        label={t('homepage.field.showCourses')}
        checked={props.show_courses}
        onChange={(event) => onChange({ show_courses: event.target.checked })}
      />
      <Checkbox
        label={t('homepage.field.showStudents')}
        checked={props.show_students}
        onChange={(event) => onChange({ show_students: event.target.checked })}
      />
      <Checkbox
        label={t('homepage.field.showInstructors')}
        checked={props.show_instructors}
        onChange={(event) => onChange({ show_instructors: event.target.checked })}
      />
      <Checkbox
        label={t('homepage.field.showCategories')}
        checked={props.show_categories}
        onChange={(event) => onChange({ show_categories: event.target.checked })}
      />
      <Problem text={problems['show_courses']} />
    </>
  )
}

function RichTextFields({ props, problems, onChange }: FieldsProps<'rich_text_media'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <RichTextEditor
        label={t('homepage.field.body')}
        value={props.body_html}
        error={problems['body_html']}
        onChange={(body_html) => onChange({ body_html })}
      />
      <ChoiceField
        label={t('homepage.field.mediaPosition')}
        value={props.media_position}
        choices={{
          left: 'homepage.field.mediaPosition.left',
          right: 'homepage.field.mediaPosition.right',
          top: 'homepage.field.mediaPosition.top',
          none: 'homepage.field.mediaPosition.none',
        }}
        error={problems['media_position']}
        onChange={(media_position) => onChange({ media_position })}
      />
      {props.media_position !== 'none' && (
        <>
          <MediaField
            value={props.media_url}
            error={problems['media_url']}
            onChange={(media_url) => onChange({ media_url })}
          />
          {props.media_url !== '' && (
            <TextField
              label={t('homepage.field.mediaAlt')}
              hint={t('homepage.field.mediaAltHint')}
              value={props.media_alt}
              maxLength={MAX.short}
              error={problems['media_alt']}
              onChange={(media_alt) => onChange({ media_alt })}
            />
          )}
        </>
      )}
    </>
  )
}

function FeatureFields({ props, problems, onChange }: FieldsProps<'feature_cards'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Textarea
        label={t('homepage.field.subtitle')}
        value={props.subtitle}
        maxLength={MAX.lead}
        rows={2}
        error={problems['subtitle']}
        onChange={(event) => onChange({ subtitle: event.target.value })}
      />
      <ChoiceField
        label={t('homepage.field.columns')}
        value={props.columns === 2 ? '2' : '3'}
        choices={{ '2': 'homepage.field.columns.2', '3': 'homepage.field.columns.3' }}
        error={problems['columns']}
        onChange={(columns) => onChange({ columns: columns === '2' ? 2 : 3 })}
      />
      <ItemList
        legend={t('homepage.field.cards')}
        items={props.items}
        max={MAX_FEATURE_CARDS}
        emptyItem={EMPTY_FEATURE}
        addLabel={t('homepage.field.addCard')}
        itemName={(number) => t('homepage.field.card', { number })}
        onChange={(items) => onChange({ items })}
      >
        {(item, change, index) => (
          <>
            <Select
              label={t('homepage.field.icon')}
              value={item.icon}
              options={ICONS.map((icon) => ({
                value: icon,
                label: t(`homepage.field.icon.${icon}`),
              }))}
              error={problems[`items[${index}].icon`]}
              onChange={(event) => {
                const icon = ICONS.find((name) => name === event.target.value)
                if (icon !== undefined) {
                  change({ icon })
                }
              }}
            />
            <TextField
              label={t('homepage.field.title')}
              value={item.title}
              maxLength={MAX.card}
              error={problems[`items[${index}].title`]}
              onChange={(title) => change({ title })}
            />
            <Textarea
              label={t('homepage.field.description')}
              value={item.description}
              maxLength={MAX.lead}
              rows={3}
              error={problems[`items[${index}].description`]}
              onChange={(event) => change({ description: event.target.value })}
            />
            <LinkField
              label={t('homepage.field.href')}
              value={item.href}
              error={problems[`items[${index}].href`]}
              onChange={(href) => change({ href })}
            />
          </>
        )}
      </ItemList>
    </>
  )
}

function CtaFields({ props, problems, onChange }: FieldsProps<'cta_banner'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Textarea
        label={t('homepage.field.description')}
        value={props.description}
        maxLength={MAX.lead}
        rows={3}
        error={problems['description']}
        onChange={(event) => onChange({ description: event.target.value })}
      />
      <TextField
        label={t('homepage.field.buttonLabel')}
        value={props.button_label}
        maxLength={MAX.label}
        error={problems['button_label']}
        onChange={(button_label) => onChange({ button_label })}
      />
      <LinkField
        label={t('homepage.field.buttonHref')}
        hint={t('homepage.field.hrefHint')}
        value={props.button_href}
        error={problems['button_href']}
        onChange={(button_href) => onChange({ button_href })}
      />
      <ChoiceField
        label={t('homepage.field.variant')}
        value={props.variant}
        choices={{
          primary: 'homepage.field.variant.primary',
          subtle: 'homepage.field.variant.subtle',
        }}
        error={problems['variant']}
        onChange={(variant) => onChange({ variant })}
      />
    </>
  )
}

function FaqFields({ props, problems, onChange }: FieldsProps<'faq_accordion'>) {
  const { t } = useI18n()
  return (
    <>
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <ItemList
        legend={t('homepage.field.questions')}
        items={props.items}
        max={MAX_QUESTIONS}
        emptyItem={EMPTY_QUESTION}
        addLabel={t('homepage.field.addQuestion')}
        itemName={(number) => t('homepage.field.questionItem', { number })}
        onChange={(items) => onChange({ items })}
      >
        {(item, change, index) => (
          <>
            <TextField
              label={t('homepage.field.question')}
              value={item.question}
              maxLength={MAX.short}
              error={problems[`items[${index}].question`]}
              onChange={(question) => change({ question })}
            />
            <Textarea
              label={t('homepage.field.answer')}
              value={item.answer}
              maxLength={MAX.answer}
              rows={4}
              error={problems[`items[${index}].answer`]}
              onChange={(event) => change({ answer: event.target.value })}
            />
          </>
        )}
      </ItemList>
    </>
  )
}

function VideoFields({ props, problems, onChange }: FieldsProps<'safe_video_embed'>) {
  const { t } = useI18n()
  const isBad = props.embed_url.trim() !== '' && videoEmbedUrl(props.embed_url) === null
  return (
    <>
      <TextField
        label={t('homepage.field.videoUrl')}
        hint={t('homepage.field.videoHint')}
        inputMode="url"
        value={props.embed_url}
        maxLength={MAX.address}
        error={isBad ? t('homepage.invalid.video') : problems['embed_url']}
        onChange={(embed_url) => onChange({ embed_url })}
      />
      <TextField
        label={t('homepage.field.title')}
        value={props.title}
        maxLength={MAX.heading}
        error={problems['title']}
        onChange={(title) => onChange({ title })}
      />
      <Textarea
        label={t('homepage.field.caption')}
        value={props.caption}
        maxLength={MAX.caption}
        rows={2}
        error={problems['caption']}
        onChange={(event) => onChange({ caption: event.target.value })}
      />
    </>
  )
}

function SpacerFields({ props, problems, onChange }: FieldsProps<'spacer_divider'>) {
  const { t } = useI18n()
  return (
    <>
      <ChoiceField
        label={t('homepage.field.height')}
        value={props.height}
        choices={{
          sm: 'homepage.field.height.sm',
          md: 'homepage.field.height.md',
          lg: 'homepage.field.height.lg',
        }}
        error={problems['height']}
        onChange={(height) => onChange({ height })}
      />
      <Checkbox
        label={t('homepage.field.showDivider')}
        checked={props.show_divider}
        onChange={(event) => onChange({ show_divider: event.target.checked })}
      />
    </>
  )
}

export interface WidgetFieldsProps {
  readonly widget: HomepageWidget
  readonly problems: FieldProblems
  readonly onChange: (widget: HomepageWidget) => void
}

/** The form for the properties of a widget, one for each type. */
export function WidgetFields({ widget, problems, onChange }: WidgetFieldsProps) {
  switch (widget.type) {
    case 'hero_banner':
      return (
        <HeroFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'featured_courses':
      return (
        <CoursesFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'portal_announcements':
      return (
        <AnnouncementFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'academic_agenda_term':
      return (
        <AgendaFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'institution_stats':
      return (
        <StatsFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'rich_text_media':
      return (
        <RichTextFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'feature_cards':
      return (
        <FeatureFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'cta_banner':
      return (
        <CtaFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'faq_accordion':
      return (
        <FaqFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'safe_video_embed':
      return (
        <VideoFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    case 'spacer_divider':
      return (
        <SpacerFields
          props={widget.props}
          problems={problems}
          onChange={(patch) => onChange({ ...widget, props: { ...widget.props, ...patch } })}
        />
      )
    default:
      return null
  }
}
