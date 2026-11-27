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
