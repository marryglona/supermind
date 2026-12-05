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
import { Image01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { sanitizeImageSrc, type ImageNode } from 'stream-markdown-parser'

import { Button } from '@/components/ui/button'

type ResponseImageProps = {
  node: ImageNode
}

const INLINE_IMAGE_DATA_RE = /^data:image\//i

/**
 * Absolute http(s) image URL from untrusted markdown. Loading it reveals the
 * reader's IP address to that host and sends a GET request on their behalf,
 * so it is only fetched after the reader asks for it. Relative URLs would hit
 * this console's own origin and are not loaded at all.
 */
function parseRemoteImageUrl(src: string): URL | null {
  let url: URL
  try {
    url = new URL(src)
  } catch {
    return null
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    return null
  }
  return url
}

export function ResponseImage(props: ResponseImageProps) {
  const { t } = useTranslation()
  const [hasError, setHasError] = useState(false)
  const [approvedSrc, setApprovedSrc] = useState<string | null>(null)
  const src = sanitizeImageSrc(props.node.src)
  const remoteUrl = parseRemoteImageUrl(src)
  const isInlineImage = INLINE_IMAGE_DATA_RE.test(src)

  if (hasError || (!remoteUrl && !isInlineImage)) {
    return (
      <span className='border-border/70 text-muted-foreground my-4 inline-flex rounded-md border px-3 py-2 text-xs italic'>
        {props.node.alt || t('Image not available')}
      </span>
    )
  }

  if (remoteUrl && approvedSrc !== src) {
    return (
      <span className='border-border/70 text-muted-foreground my-4 inline-flex max-w-full flex-wrap items-center gap-2 rounded-md border px-3 py-2 text-xs'>
        <HugeiconsIcon
          aria-hidden='true'
          className='size-4 shrink-0'
          icon={Image01Icon}
        />
        {props.node.alt && (
          <span className='min-w-0 truncate italic'>{props.node.alt}</span>
        )}
        <span className='min-w-0 break-all'>
          {t('External image from {{host}}', { host: remoteUrl.host })}
        </span>
        <Button
          onClick={() => setApprovedSrc(src)}
          size='xs'
          type='button'
          variant='outline'
        >
          {t('Load image')}
        </Button>
      </span>
    )
  }

  return (
    <img
      alt={props.node.alt}
      className='border-border/70 my-4 block h-auto max-h-96 max-w-full rounded-lg border object-contain'
      loading='lazy'
      onError={() => setHasError(true)}
      referrerPolicy='no-referrer'
      src={src}
      title={props.node.title ?? undefined}
    />
  )
}
