import { ArrowDown, ArrowUp, Lock, Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { Button, Checkbox, Input, Select, Textarea } from '../../../components/ui/index.ts'
import { useI18n } from '../../../core/i18n/index.ts'
import { ConfirmDialog } from '../../courses/components/ConfirmDialog.tsx'
import { ErrorNotice } from '../../courses/components/Feedback.tsx'
import { toFormError } from '../../courses/utils/format.ts'
import {
  DATABASE_FIELD_TYPES,
  isDatabaseFieldType,
  parseDatabaseFieldDraft,
} from '../database/guards.ts'
import type { DatabaseFieldDraft } from '../database/guards.ts'
import type { DatabaseDetail, DatabaseField } from '../database/types.ts'
import { useDatabaseMutations } from '../database/useDatabaseQueries.ts'

export interface DatabaseFieldManagerPanelProps {
  readonly detail: DatabaseDetail
}

const EMPTY_FIELD_DRAFT: DatabaseFieldDraft = {
  name: '',
  fieldType: 'text',
  description: '',
  required: false,
  showInList: true,
  optionsText: '',
}

function draftFromField(field: DatabaseField): DatabaseFieldDraft {
  return {
    name: field.name,
    fieldType: field.field_type,
    description: field.description,
    required: field.required,
    showInList: field.show_in_list,
    optionsText: field.options.join('\n'),
  }
}

export function DatabaseFieldManagerPanel({ detail }: DatabaseFieldManagerPanelProps) {
  const { t, locale } = useI18n()
  const { fields, activity } = detail
  const { createField, updateField, deleteField, reorderFields } = useDatabaseMutations(activity.id)

  const [editingId, setEditingId] = useState<string | 'new' | null>(null)
  const [draft, setDraft] = useState<DatabaseFieldDraft>(EMPTY_FIELD_DRAFT)
  const [formErrors, setFormErrors] = useState<Readonly<Record<string, string>>>({})
  const [bannerError, setBannerError] = useState<string | null>(null)
  const [deletingTarget, setDeletingTarget] = useState<DatabaseField | null>(null)

  const editingField =
    editingId !== null && editingId !== 'new'
      ? fields.find((f) => f.id === editingId)
      : undefined
  const isTypeLocked = editingField?.locked === true

  const typeOptions = DATABASE_FIELD_TYPES.map((ft) => ({
    value: ft,
    label: t(`activity.database.type_${ft}`),
  }))

  const openNew = () => {
    setEditingId('new')
    setDraft(EMPTY_FIELD_DRAFT)
    setFormErrors({})
    setBannerError(null)
  }

  const openEdit = (field: DatabaseField) => {
    setEditingId(field.id)
    setDraft(draftFromField(field))
    setFormErrors({})
    setBannerError(null)
  }

  const closeEditor = () => {
    setEditingId(null)
    setFormErrors({})
    setBannerError(null)
  }

  const handleSave = async (event: React.FormEvent) => {
    event.preventDefault()
    setFormErrors({})
    setBannerError(null)

    const parsed = parseDatabaseFieldDraft(draft)
    if (!parsed.ok) {
      if (parsed.problem.field === 'name') {
        setFormErrors({
          name:
            parsed.problem.kind === 'required'
              ? t('activity.database.errFieldNameRequired')
              : t('activity.database.errFieldNameTooLong'),
        })
      } else {
        const msg =
          parsed.problem.kind === 'required'
            ? t('activity.database.errOptionsRequired')
            : parsed.problem.kind === 'duplicate'
              ? t('activity.database.errOptionsDuplicate')
              : t('activity.database.errOptionsTooMany')
        setFormErrors({ options: msg })
      }
      return
    }

    try {
      if (editingId === 'new') {
        await createField.mutateAsync(parsed.value)
      } else if (editingId !== null) {
        await updateField.mutateAsync({ fieldId: editingId, input: parsed.value })
      }
      closeEditor()
    } catch (err) {
      const formErr = toFormError(
        err,
        { 403: t('activity.database.forbidden') },
        {
          database_field_name_taken: t('activity.database.errFieldNameTaken'),
          database_field_type_locked: t('activity.database.errFieldTypeLocked'),
        },
        locale,
      )
      setFormErrors(formErr.fields)
      setBannerError(formErr.message)
    }
  }

  const moveField = async (index: number, delta: -1 | 1) => {
    const nextIdx = index + delta
    if (nextIdx < 0 || nextIdx >= fields.length) {
      return
    }
    const ordered = fields.map((f) => f.id)
    const current = ordered[index]
    const swap = ordered[nextIdx]
    if (current === undefined || swap === undefined) {
      return
    }
    ordered[index] = swap
    ordered[nextIdx] = current
    setBannerError(null)
    try {
      await reorderFields.mutateAsync(ordered)
    } catch (err) {
      setBannerError(toFormError(err, { 403: t('activity.database.forbidden') }, {}, locale).message)
    }
  }

  const needsOptions = draft.fieldType === 'select' || draft.fieldType === 'multiselect'
  const saving = createField.isPending || updateField.isPending

  return (
    <section className="space-y-6 rounded-md border border-border bg-surface p-5 shadow-card sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="font-display text-lg font-medium text-text">
            {t('activity.database.fieldsHeading')}
          </h2>
          <p className="max-w-prose text-sm text-text-muted">
            {t('activity.database.fieldsDesc')}
          </p>
        </div>
        {editingId === null && (
          <Button size="sm" onClick={openNew}>
            <Plus className="h-4 w-4" aria-hidden="true" />
            {t('activity.database.addFieldBtn')}
          </Button>
        )}
      </div>

      {bannerError !== null && <ErrorNotice message={bannerError} />}

      {fields.some((f) => f.locked) && (
        <p className="rounded-sm border border-border bg-surface-muted/70 px-3 py-2 text-xs text-text-muted">
          {t('activity.database.fieldsLockedHint')}
        </p>
      )}

      {editingId !== null && (
        <form onSubmit={handleSave} className="space-y-4 border-y border-border py-5">
          <h3 className="font-display text-base font-medium text-text">
            {editingId === 'new'
              ? t('activity.database.newFieldTitle')
              : t('activity.database.editFieldTitle')}
          </h3>

          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label={t('activity.database.fieldNameLabel')}
              name="field_name"
              value={draft.name}
              onChange={(e) => setDraft((prev) => ({ ...prev, name: e.target.value }))}
              error={formErrors['name']}
              maxLength={120}
              required
            />
            <Select
              label={t('activity.database.fieldTypeLabel')}
              name="field_type"
              value={draft.fieldType}
              options={typeOptions}
              disabled={isTypeLocked}
              hint={isTypeLocked ? t('activity.database.fieldTypeLockedHint') : undefined}
              onChange={(e) => {
                if (isDatabaseFieldType(e.target.value)) {
                  setDraft((prev) => ({ ...prev, fieldType: e.target.value as typeof prev.fieldType }))
                }
              }}
            />
          </div>

          <Input
            label={t('activity.database.fieldDescLabel')}
            name="field_description"
            value={draft.description}
            onChange={(e) => setDraft((prev) => ({ ...prev, description: e.target.value }))}
            maxLength={500}
          />

          {needsOptions && (
            <Textarea
              label={t('activity.database.fieldOptionsLabel')}
              hint={t('activity.database.fieldOptionsHint')}
              name="field_options"
              rows={4}
              value={draft.optionsText}
              onChange={(e) => setDraft((prev) => ({ ...prev, optionsText: e.target.value }))}
              error={formErrors['options']}
              required
            />
          )}

          <div className="flex flex-wrap gap-6">
            <Checkbox
              label={t('activity.database.fieldRequiredLabel')}
              checked={draft.required}
              onChange={(e) => setDraft((prev) => ({ ...prev, required: e.target.checked }))}
            />
            <Checkbox
              label={t('activity.database.fieldShowInListLabel')}
              checked={draft.showInList}
              onChange={(e) => setDraft((prev) => ({ ...prev, showInList: e.target.checked }))}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-2">
            <Button type="submit" size="sm" disabled={saving}>
              {saving ? t('common.saving') : t('common.saveChanges')}
            </Button>
            <Button type="button" variant="ghost" size="sm" onClick={closeEditor} disabled={saving}>
              {t('common.cancel')}
            </Button>
          </div>
        </form>
      )}

      {fields.length === 0 ? (
        <p className="border-t border-border pt-4 text-sm text-text-muted">
          {t('activity.database.fieldsEmpty')}
        </p>
      ) : (
        <ul className="divide-y divide-border border-t border-border">
          {fields.map((field, index) => (
            <li
              key={field.id}
              className="flex flex-wrap items-start justify-between gap-3 py-3.5"
            >
              <div className="min-w-0 flex-1 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-mono text-xs tabular-nums text-text-muted">
                    {index + 1}.
                  </span>
                  <span className="text-sm font-semibold text-text">{field.name}</span>
                  <span className="rounded-sm bg-surface-muted px-1.5 py-0.5 text-xs text-text-muted">
                    {t(`activity.database.type_${field.field_type}`)}
                  </span>
                  {field.required && (
                    <span className="text-xs font-medium text-accent-foreground">
                      {t('activity.database.badgeRequired')}
                    </span>
                  )}
                  {!field.show_in_list && (
                    <span className="text-xs text-text-muted">
                      {t('activity.database.badgeDetailOnly')}
                    </span>
                  )}
                  {field.locked && (
                    <span className="inline-flex items-center gap-1 text-xs text-text-muted">
                      <Lock className="h-3 w-3" aria-hidden="true" />
                      {t('activity.database.badgeTypeLocked')}
                    </span>
                  )}
                </div>
                {field.description !== '' && (
                  <p className="text-xs text-text-muted">{field.description}</p>
                )}
                {field.options.length > 0 && (
                  <p className="text-xs text-text-muted">
                    {t('activity.database.optionsPreview', { list: field.options.join(', ') })}
                  </p>
                )}
              </div>

              <div className="flex items-center gap-1">
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={index === 0 || reorderFields.isPending}
                  aria-label={t('activity.database.moveFieldUpAria', { name: field.name })}
                  onClick={() => void moveField(index, -1)}
                >
                  <ArrowUp className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={index === fields.length - 1 || reorderFields.isPending}
                  aria-label={t('activity.database.moveFieldDownAria', { name: field.name })}
                  onClick={() => void moveField(index, 1)}
                >
                  <ArrowDown className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={t('activity.database.editFieldAria', { name: field.name })}
                  onClick={() => openEdit(field)}
                >
                  <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
                <Button
                  variant="ghost-danger"
                  size="sm"
                  aria-label={t('activity.database.deleteFieldAria', { name: field.name })}
                  onClick={() => setDeletingTarget(field)}
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}

      {deletingTarget !== null && (
        <ConfirmDialog
          title={t('activity.database.deleteFieldTitle')}
          confirmLabel={t('common.delete')}
          pendingLabel={t('common.deleting')}
          errorByStatus={{ 403: t('activity.database.forbidden') }}
          onConfirm={async () => {
            await deleteField.mutateAsync(deletingTarget.id)
            if (editingId === deletingTarget.id) {
              closeEditor()
            }
          }}
          onClose={() => setDeletingTarget(null)}
        >
          <p>{t('activity.database.deleteFieldConfirm', { name: deletingTarget.name })}</p>
        </ConfirmDialog>
      )}
    </section>
  )
}
