import type { ButtonHTMLAttributes } from 'react'

import { cn } from '../ui/utils'

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: 'primary' | 'outline'
}

export function Button({
  className,
  variant = 'primary',
  type = 'button',
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        'ui-button',
        variant === 'outline' ? 'ui-button-outline' : 'ui-button-primary',
        className,
      )}
      {...props}
    />
  )
}
