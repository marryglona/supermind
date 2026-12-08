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
import {
  animate,
  useMotionValue,
  useMotionValueEvent,
  useReducedMotion,
} from 'motion/react'
import { useEffect, useState } from 'react'

import { MOTION_TRANSITION } from '@/lib/motion'

interface CountUpProps {
  /** A whole-unit amount, such as quota units or a request count. */
  value: number
  format: (value: number) => string
}

/**
 * Counts a metric up from zero when it first appears; values that arrive
 * after that show as they are. While it counts, assistive technology reads
 * the final value. With reduced motion it shows the final value at once.
 */
export function CountUp(props: CountUpProps) {
  const shouldReduceMotion = useReducedMotion()
  const count = useMotionValue(0)
  const [shown, setShown] = useState(0)
  const [settled, setSettled] = useState(Boolean(shouldReduceMotion))
  const isCounting = !settled && Number.isFinite(props.value)

  useMotionValueEvent(count, 'change', (latest) => setShown(Math.round(latest)))

  useEffect(() => {
    if (!isCounting) return
    // A value that arrives mid-count retargets the running count.
    const controls = animate(count, props.value, {
      ...MOTION_TRANSITION.signature,
      onComplete: () => setSettled(true),
    })
    return () => controls.stop()
  }, [count, isCounting, props.value])

  const finalText = props.format(props.value)
  if (!isCounting) return finalText

  return (
    <>
      <span aria-hidden='true'>{props.format(shown)}</span>
      <span className='sr-only'>{finalText}</span>
    </>
  )
}
