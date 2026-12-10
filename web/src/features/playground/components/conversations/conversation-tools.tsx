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
import { ChatsCircleIcon, NotePencilIcon } from '@phosphor-icons/react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PromptInputButton } from '@/components/ai-elements/prompt-input'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from '@/components/ui/sheet'

import {
  ConversationList,
  type ConversationListProps,
} from './conversation-list'

/**
 * When the chat pane is too narrow to show the saved conversations beside
 * it, they open from the input's tools in a sheet.
 */
export function ConversationTools(props: ConversationListProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)

  return (
    <>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger
          render={
            <PromptInputButton
              aria-label={t('Conversations')}
              className='text-muted-foreground hover:text-foreground font-medium @4xl/playground:hidden'
              variant='ghost'
            >
              <ChatsCircleIcon size={16} />
            </PromptInputButton>
          }
        />
        <SheetContent side='left' className='w-72 gap-0 p-0 sm:max-w-72'>
          <SheetHeader className='border-b px-4 py-3'>
            <SheetTitle>{t('Conversations')}</SheetTitle>
          </SheetHeader>
          <ConversationList
            {...props}
            className='flex-1'
            onSelect={(id) => {
              setOpen(false)
              props.onSelect(id)
            }}
            onNew={() => {
              setOpen(false)
              props.onNew()
            }}
          />
        </SheetContent>
      </Sheet>
      <PromptInputButton
        aria-label={t('New chat')}
        className='text-muted-foreground hover:text-foreground font-medium @4xl/playground:hidden'
        disabled={props.disabled}
        onClick={props.onNew}
        variant='ghost'
      >
        <NotePencilIcon size={16} />
      </PromptInputButton>
    </>
  )
}
