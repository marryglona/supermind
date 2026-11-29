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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { toast } from 'sonner'
import { expect, test, vi } from 'vitest'

import { api } from '@/lib/api'

import { useSettingsForm } from '../hooks/use-settings-form'
import { useUpdateOption } from '../hooks/use-update-option'

test('saving a legal document immediately refreshes the settings, public flags and cached document', async () => {
  const client = new QueryClient()
  const key = 'legal.user_agreement'
  const options = { success: true, data: [{ key, value: 'previous' }] }
  client.setQueryData(['system-options'], options)
  client.setQueryData(['user-agreement'], 'previous')
  client.setQueryData(['status'], { user_agreement_enabled: false })
  vi.spyOn(api, 'put').mockResolvedValue({ data: { success: true } })
  const { result } = renderHook(useUpdateOption, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  })
  await act(() => result.current.mutateAsync({ key, value: 'updated' }))
  expect(client.getQueryData(['system-options'])).toEqual({
    ...options,
    data: [{ key, value: 'updated' }],
  })
  expect(client.getQueryState(['user-agreement'])?.isInvalidated).toBe(true)
  expect(client.getQueryState(['status'])?.isInvalidated).toBe(true)
})

test('a partially failed save reports the error without confirming success', async () => {
  const client = new QueryClient()
  const success = vi.spyOn(toast, 'success')
  const error = vi.spyOn(toast, 'error')
  const put = vi
    .spyOn(api, 'put')
    .mockResolvedValueOnce({ data: { success: true } })
    .mockResolvedValueOnce({
      data: { success: false, message: 'Could not save groups' },
    })
  const { result } = renderHook(useUpdateOption, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  })
  await act(async () => {
    await expect(
      result.current.saveOptions([
        { key: 'GroupRatio', value: '{}' },
        { key: 'UserUsableGroups', value: '{}' },
        { key: 'AutoGroups', value: '[]' },
      ])
    ).rejects.toThrow()
  })
  expect(put).toHaveBeenCalledTimes(2)
  expect(error).toHaveBeenCalledTimes(1)
  expect(success).not.toHaveBeenCalled()
})

test('a failed setting save keeps the previous cached value', async () => {
  const client = new QueryClient()
  client.setQueryData(['system-options'], {
    success: true,
    data: [{ key: 'Notice', value: 'previous' }],
  })
  vi.spyOn(api, 'put').mockRejectedValue(new Error('save failed'))
  const { result } = renderHook(useUpdateOption, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  })
  await expect(
    act(() => result.current.mutateAsync({ key: 'Notice', value: 'draft' }))
  ).rejects.toThrow('save failed')
  expect(client.getQueryData(['system-options'])).toMatchObject({
    data: [{ key: 'Notice', value: 'previous' }],
  })
})

test('a server refresh updates clean fields without losing another unsaved edit', () => {
  const { result, rerender } = renderHook(
    ({ name, address }) =>
      useSettingsForm({
        defaultValues: { name, address },
        onSubmit: vi.fn(),
      }),
    { initialProps: { name: 'old', address: 'before' } }
  )
  act(() =>
    result.current.form.setValue('name', 'draft', { shouldDirty: true })
  )
  rerender({ name: 'old', address: 'after' })
  expect(result.current.form.getValues()).toEqual({
    name: 'draft',
    address: 'after',
  })
})

test('edits made while saving remain in the form after the save completes', async () => {
  let resolveSave!: () => void
  const save = vi.fn(
    () => new Promise<void>((resolve) => (resolveSave = resolve))
  )
  const { result } = renderHook(() =>
    useSettingsForm({
      defaultValues: { name: 'old', footer: 'before' },
      onSubmit: async (_data, _changed) => save(),
    })
  )
  act(() =>
    result.current.form.setValue('name', 'saved', { shouldDirty: true })
  )
  let submit!: Promise<void>
  act(() => {
    submit = result.current.handleSubmit({
      preventDefault: vi.fn(),
      persist: vi.fn(),
    } as never)
  })
  await waitFor(() => expect(resolveSave).toBeTypeOf('function'))
  act(() =>
    result.current.form.setValue('footer', 'typed while saving', {
      shouldDirty: true,
    })
  )
  await act(async () => {
    resolveSave()
    await submit
  })
  expect(result.current.form.getValues()).toEqual({
    name: 'saved',
    footer: 'typed while saving',
  })
})
