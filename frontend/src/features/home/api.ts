import type { HealthResponse } from '$contract'
import { getJson } from '$shared/api/client'

export const getHealth = () => getJson<HealthResponse>('/api/health')
