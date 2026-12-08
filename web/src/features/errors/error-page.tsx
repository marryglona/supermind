/*
Copyright (C) 2023-2026 SuperMind

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

*/
import type { ReactNode } from 'react'

import { TerminalCaret } from '@/components/terminal-caret'
import { cn } from '@/lib/utils'

interface ErrorPageProps {
  status?: number
  title: string
  description: ReactNode
  children?: ReactNode
  className?: string
}

export function ErrorPage(props: ErrorPageProps) {
  const Title = props.status === undefined ? 'h1' : 'h2'
  return (
    // The page brings its own canvas; inside the console it keeps the dot
    // grid of the workspace it sits on instead of drawing a second one.
    <main
      className={cn(
        'dot-grid halo flex min-h-svh items-center justify-center px-4 py-10 in-data-[slot=sidebar-inset]:[background-image:none]',
        props.className
      )}
    >
      <div className='flex w-full max-w-md flex-col gap-3'>
        {props.status !== undefined && (
          <h1 className='mb-2 font-mono text-7xl leading-none font-semibold tracking-[-0.04em] tabular-nums sm:text-8xl'>
            {props.status}
            <TerminalCaret />
          </h1>
        )}
        <Title className='text-2xl font-semibold tracking-tight text-balance'>
          {props.title}
        </Title>
        <p className='text-muted-foreground text-sm leading-relaxed text-pretty'>
          {props.description}
        </p>
        {props.children && (
          <div className='mt-3 flex flex-wrap gap-2'>{props.children}</div>
        )}
      </div>
    </main>
  )
}
