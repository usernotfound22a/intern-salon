import type { HTMLAttributes, LabelHTMLAttributes, ReactNode } from 'react'

import { cn } from '../ui/utils'

export function Label({
  className,
  ...props
}: LabelHTMLAttributes<HTMLLabelElement>) {
  return <label className={cn('ui-label', className)} {...props} />
}

export function Field({
  className,
  children,
  ...props
}: HTMLAttributes<HTMLDivElement> & { children: ReactNode }) {
  return (
    <div className={cn('ui-field', className)} {...props}>
      {children}
    </div>
  )
}
