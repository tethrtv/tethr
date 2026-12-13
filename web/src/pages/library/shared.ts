import { useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'
import type { components, paths } from '../../api/schema'

export type Shelf = components['schemas']['LibraryShelf']

export type Page = components['schemas']['LibraryPage']

export type Detail = components['schemas']['LibraryDetail']

export type Query = NonNullable<paths['/v1/library']['get']['parameters']['query']>

export type Format = components['schemas']['LibraryFormat']

export const n = (x: number) => x.toLocaleString('en-GB')

export async function loaded<T>(request: Promise<{ data?: T; error?: unknown }>): Promise<T> {
  const { data, error } = await request
  if (error) throw error
  if (data === undefined) throw new Error('That didn’t load. Try again in a moment.')
  return data
}

export const alreadyOwned = 'That copy was already on your shelves.'

export function useRefreshLibrary() {
  const queries = useQueryClient()
  return () => queries.invalidateQueries({ queryKey: ['library'] })
}

export const opened = new EventTarget()

export function useOnlyOpen(open: boolean, close: () => void) {
  const me = useRef(Symbol())
  useEffect(() => {
    if (open) opened.dispatchEvent(new CustomEvent('open', { detail: me.current }))
  }, [open])
  useEffect(() => {
    const onOpen = (ev: Event) => {
      if ((ev as CustomEvent).detail !== me.current) close()
    }
    opened.addEventListener('open', onOpen)
    return () => opened.removeEventListener('open', onOpen)
  }, [close])
}

export function useArrowKeys(active: boolean, move: (step: number) => void) {
  useEffect(() => {
    if (!active) return
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return
      if (ev.altKey || ev.metaKey || ev.ctrlKey || ev.shiftKey) return
      const target = ev.target as HTMLElement | null
      if (target?.closest('input, textarea, select') || document.querySelector('dialog[open]')) return
      ev.preventDefault()
      move(ev.key === 'ArrowRight' ? 1 : -1)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [active, move])
}

export function useInView<T extends HTMLElement>(on: boolean) {
  const ref = useRef<T>(null)
  useEffect(() => {
    if (on) ref.current?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [on])
  return ref
}
