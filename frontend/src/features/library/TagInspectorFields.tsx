import type { TrackTags } from '../../shared/api'
import { EDIT_FIELDS, FIELD_LABELS, hasMixedValues, selectedValue, type EditField } from './model'

const numericFields: readonly EditField[] = ['year', 'track_number', 'track_total', 'disc_number', 'disc_total']

export function TagInspectorFields({ tracks, disabled = false, onChange }: {
  tracks: TrackTags[]
  disabled?: boolean
  onChange: (field: EditField, value: string) => void
}) {
  return <div className="tag-inspector-fields">{EDIT_FIELDS.map((field) => <label key={field}>{FIELD_LABELS[field]}<input
    type={numericFields.includes(field) ? 'number' : 'text'}
    value={selectedValue(tracks, field)}
    placeholder={hasMixedValues(tracks, field) ? 'Смешанные значения' : undefined}
    disabled={disabled || !tracks.length}
    onChange={(event) => onChange(field, event.target.value)}
  /></label>)}</div>
}
