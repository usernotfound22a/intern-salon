import type { HTMLAttributes, ReactNode } from 'react'

import { cn } from '../ui/utils'

type CardProps = HTMLAttributes<HTMLDivElement> & {
  children: ReactNode
}

export function Card({ className, children, ...props }: CardProps) {
  return (
    <div className={cn('ui-card', className)} {...props}>
      {children}
    </div>
  )
}
