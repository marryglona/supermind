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
import { z } from 'zod'

export function validateSetupUsername(value: string) {
  const username = value.trim()
  if (!username) return 'Please enter an administrator username'
  return [...username].length <= 12 || 'Username must be 12 characters or fewer'
}

export const usernameSchema = z
  .string()
  .trim()
  .min(1, 'Please enter your username')
  .refine(
    (name) => [...name].length <= 20,
    'Username must be 20 characters or fewer'
  )
