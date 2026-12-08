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
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

/**
 * Sidebar groups the user folded away, by group id. A group not listed is
 * open, so a group added later starts open. The admin group starts folded:
 * it is the longest, and the sidebar keeps the everyday pages in view.
 */
type SidebarGroupsState = {
  collapsed: string[]
  setGroupOpen: (id: string, open: boolean) => void
}

export const useSidebarGroupsStore = create<SidebarGroupsState>()(
  persist(
    (set) => ({
      collapsed: ['admin'],
      setGroupOpen: (id, open) =>
        set((state) => {
          const isCollapsed = state.collapsed.includes(id)
          if (open === !isCollapsed) return state
          return {
            collapsed: open
              ? state.collapsed.filter((item) => item !== id)
              : [...state.collapsed, id],
          }
        }),
    }),
    {
      name: 'supermind:sidebar:v1:collapsed-groups',
      partialize: (state) => ({ collapsed: state.collapsed }),
    }
  )
)
