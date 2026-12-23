import { useQuery } from '@tanstack/react-query'
import { api } from './api/client'
import { clock } from './format'

export function useSignUps() {
  return useQuery({
    queryKey: ['signups'],
    staleTime: 60_000,
    queryFn: async () => {
      const { data, error } = await api.GET('/v1/signups')
      if (error) throw error
      return data ?? null
    },
  })
}

export function reopening(iso: string | undefined, now = new Date()) {
  if (!iso) return 'within a day'
  const sameDay = new Date(iso).toDateString() === now.toDateString()
  return sameDay ? `at ${clock(iso)}` : `at ${clock(iso)} tomorrow`
}
