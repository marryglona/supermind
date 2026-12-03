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
export const DEFAULT_ENDPOINT = '/api/pricing'

// ---------------------------------------------------------------------------
// Built-in upstream price preset
//
// The backend (`controller/ratio_sync.go`) synthesizes a virtual models.dev
// channel and returns it in the syncable channels response. The constants
// below mirror the backend literals one-to-one; do NOT translate the name
// because it is a wire-protocol identifier, not a user-facing label.
// Identification on the frontend relies on the stable negative ID.
// ---------------------------------------------------------------------------

export const MODELS_DEV_PRESET_ID = -101
export const MODELS_DEV_PRESET_NAME = 'models.dev pricing preset'
export const MODELS_DEV_PRESET_ENDPOINT = 'https://models.dev/api.json'

export const OPENROUTER_ENDPOINT = 'openrouter'

// Backend channel type for OpenRouter (see constant/channel.go: ChannelTypeOpenRouter = 20)
export const OPENROUTER_CHANNEL_TYPE = 20

export const ENDPOINT_OPTIONS = [
  { label: 'pricing', value: '/api/pricing' },
  { label: '/v1/models', value: OPENROUTER_ENDPOINT },
  { label: 'custom', value: 'custom' },
] as const

export const CHANNEL_STATUS_CONFIG = {
  1: { label: 'Enabled', variant: 'success' as const },
  2: { label: 'Disabled', variant: 'danger' as const },
  3: { label: 'Auto Disabled', variant: 'warning' as const },
} as const
