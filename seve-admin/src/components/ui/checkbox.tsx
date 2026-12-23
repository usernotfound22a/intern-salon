import type { InputHTMLAttributes } from 'react'

function Checkbox({
  className = '',
  ...props
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>) {
  return (
    <input
      type="checkbox"
      className={`h-4 w-4 cursor-pointer rounded border border-gold/70 accent-primary ${className}`}
      {...props}
    />
  )
}

export { Checkbox }