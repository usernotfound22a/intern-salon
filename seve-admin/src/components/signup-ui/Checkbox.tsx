import type { InputHTMLAttributes } from 'react'

import { cn } from '../ui/utils'

export type CheckboxProps = InputHTMLAttributes<HTMLInputElement>

export function Checkbox({ className, type = 'checkbox', ...props }: CheckboxProps) {
  return (
    <input
      type={type}
      className={cn('ui-checkbox', className)}
      {...props}
    />
  )
}
