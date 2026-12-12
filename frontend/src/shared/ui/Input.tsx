import type { InputHTMLAttributes } from 'react'

type InputProps = InputHTMLAttributes<HTMLInputElement> & { id: string; label: string; error?: string }

export function Input({ id, label, error, className = '', ...props }: InputProps) {
  return <div className={`ui-input-field ${className}`}>
    <label htmlFor={id}>{label}</label>
    <input id={id} className="ui-input" aria-invalid={Boolean(error) || undefined} aria-describedby={error ? `${id}-error` : undefined} {...props} />
    {error && <span className="ui-input-error" id={`${id}-error`}>{error}</span>}
  </div>
}
