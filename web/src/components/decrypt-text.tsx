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
import { animate, useReducedMotion } from 'motion/react'
import { useEffect, useState } from 'react'

import { scrambleText } from '@/lib/decrypt-text'

const DECRYPT_SECONDS = 0.7

interface DecryptTextProps {
  text: string
  /** Session storage key that limits the decrypt to once per session. */
  sessionKey: string
}

/**
 * Text that decrypts into place the first time a session shows it. While it
 * runs, assistive technology reads the final text; later visits, and users
 * who ask for reduced motion, get the final text at once.
 */
export function DecryptText(props: DecryptTextProps) {
  const shouldReduceMotion = useReducedMotion()
  const [isPlaying, setIsPlaying] = useState(() => {
    if (shouldReduceMotion) return false
    try {
      return sessionStorage.getItem(props.sessionKey) === null
    } catch {
      // Without a record the decrypt would replay on every visit.
      return false
    }
  })
  const [progress, setProgress] = useState(0)

  useEffect(() => {
    if (!isPlaying) return
    try {
      sessionStorage.setItem(props.sessionKey, '1')
    } catch {
      // Unrecorded, the decrypt plays again on the next visit.
    }
    const controls = animate(0, 1, {
      duration: DECRYPT_SECONDS,
      ease: 'linear',
      onUpdate: setProgress,
      onComplete: () => setIsPlaying(false),
    })
    return () => controls.stop()
  }, [isPlaying, props.sessionKey])

  if (!isPlaying) return props.text

  return (
    <>
      <span aria-hidden='true'>{scrambleText(props.text, progress)}</span>
      <span className='sr-only'>{props.text}</span>
    </>
  )
}
