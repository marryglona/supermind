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
import type { QueryClient } from '@tanstack/react-query'

import { readCachedStatus, statusQueryOptions } from '@/lib/status-query'

export type ModuleAccess = { enabled: boolean; requireAuth: boolean }

export type HeaderNavModule = 'rankings' | 'pricing'

export function parseHeaderNavBoolean(
  raw: unknown,
  fallback: boolean
): boolean {
  if (typeof raw === 'boolean') return raw
  if (typeof raw === 'number') {
    if (raw === 1) return true
    if (raw === 0) return false
    return fallback
  }
  if (typeof raw === 'string') {
    const normalized = raw.trim().toLowerCase()
    if (normalized === 'true' || normalized === '1') return true
    if (normalized === 'false' || normalized === '0') return false
  }
  return fallback
}

/**
 * Resolve one module's access flags from an already-loaded status payload.
 *
 * Falls back to the module's default when status is missing or does not carry
 * a `SidebarModulesAdmin` entry for it. Both modules always require login.
 */
export function getModuleAccessFromStatus(
  status: Record<string, unknown> | null,
  module: HeaderNavModule
): ModuleAccess {
  const raw = status?.SidebarModulesAdmin
  try {
    const parsed: unknown =
      typeof raw === 'string' ? JSON.parse(raw || '{}') : raw
    const section = (parsed as Record<string, Record<string, unknown>> | null)
      ?.console
    return {
      enabled:
        parseHeaderNavBoolean(section?.enabled, true) &&
        parseHeaderNavBoolean(section?.[module], true),
      requireAuth: true,
    }
  } catch {
    return { enabled: true, requireAuth: true }
  }
}

/**
 * Read module access synchronously from the persisted status snapshot.
 *
 * For render paths that cannot await, such as deciding whether to show a nav
 * item. Never issues a request; use {@link getModuleAccessForGuard} when the
 * caller can await.
 */
export function getModuleAccess(module: HeaderNavModule): ModuleAccess {
  return getModuleAccessFromStatus(readCachedStatus(), module)
}

/**
 * Resolve module access for a router `beforeLoad` guard.
 *
 * Reads through the shared `['status']` cache, so a guard on a fresh page load
 * reuses the request already started during boot instead of issuing its own.
 *
 * Fresh entries resolve immediately. Stale or invalidated entries await a
 * shared refresh before deciding navigation; a background refresh cannot undo
 * a redirect already made by a guard. The backend still authorizes requests.
 *
 * On failure this fails closed, reporting the module as disabled and
 * auth-required.
 */
export async function getModuleAccessForGuard(
  queryClient: QueryClient,
  module: HeaderNavModule
): Promise<ModuleAccess> {
  try {
    const status = await queryClient.fetchQuery(statusQueryOptions)
    return getModuleAccessFromStatus(status, module)
  } catch {
    return { enabled: false, requireAuth: true }
  }
}

/**
 * Whether an admin sidebar entry is enabled by `SidebarModulesAdmin`.
 *
 * Fails open: an absent, blank, or unparsable configuration keeps every module
 * visible, so a status read that has not landed yet cannot blank the sidebar.
 */
export function isSidebarModuleEnabled(
  section: string,
  module: string
): boolean {
  const status = readCachedStatus()
  if (!status) return true

  const raw = status.SidebarModulesAdmin
  if (!raw || String(raw).trim() === '') return true

  try {
    const parsed = JSON.parse(String(raw)) as Record<
      string,
      Record<string, boolean>
    >
    const sectionConfig = parsed[section]
    if (!sectionConfig) return true
    if (sectionConfig.enabled === false) return false
    if (sectionConfig[module] === false) return false
    return true
  } catch {
    return true
  }
}
