import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { api, problemMessage } from '../api/client'
import { Button } from './Button'
import styles from './CalendarLink.module.css'
import { Slip, SlipBody, SlipFoot } from './Slip'

function useCalendar(profileID: number, enabled: boolean) {
  return useQuery({
    queryKey: ['calendar', profileID],
    enabled,
    queryFn: async () => {
      const { data, error } = await api.GET('/v1/calendar', { params: { query: { profile_id: profileID } } })
      if (error) throw error
      return data
    },
  })
}

function Subscribe({ profileID }: { profileID: number }) {
  const queries = useQueryClient()
  const link = useCalendar(profileID, true)
  const [copied, setCopied] = useState<'yes' | 'failed' | ''>('')
  const [resetting, setResetting] = useState(false)
  const reset = useMutation({
    mutationFn: async () => {
      const { data, error } = await api.POST('/v1/calendar/reset', { params: { query: { profile_id: profileID } } })
      if (error) throw error
      return data
    },
    onSuccess: (data) => {
      queries.setQueryData(['calendar', profileID], data)
      setResetting(false)
    },
  })
  const url = link.data?.url ?? ''
  const google = link.data ? `https://calendar.google.com/calendar/r?cid=${encodeURIComponent(link.data.webcal)}` : ''

  return (
    <div className={styles.subscribe}>
      <p>
        Episodes of the shows on Upcoming, from two weeks ago to three months ahead, at their air time where it’s known.
        Your calendar app picks up changes on its own schedule, usually within a day.
      </p>
      <p className={styles.field}>
        <input readOnly value={url} aria-label="Calendar link" onFocus={(e) => e.target.select()} />
        <Button
          disabled={!url}
          onClick={() => {
            navigator.clipboard.writeText(url).then(
              () => setCopied('yes'),
              () => setCopied('failed'),
            )
          }}
        >
          {copied === 'yes' ? 'Copied' : 'Copy'}
        </Button>
      </p>
      {copied === 'failed' && <p className={styles.error}>Couldn’t copy it. Select the link and copy it instead.</p>}
      {link.data && (
        <p className={styles.apps}>
          <a href={link.data.webcal} className={styles.app}>
            Open in Apple Calendar
          </a>
          <a href={google} target="_blank" rel="noreferrer" className={styles.app}>
            Add to Google Calendar
          </a>
        </p>
      )}
      <p className={styles.note}>
        Anyone with this link can see these episodes, so keep it to yourself. Air dates and times come from{' '}
        <a href="https://www.tvmaze.com" target="_blank" rel="noreferrer">
          TVmaze
        </a>{' '}
        where it has the show, and are for the first release it lists, so your channel or service may differ.
      </p>
      {resetting ? (
        <p className={styles.reset}>
          The current link stops working straight away, so you’ll need to add the new one to your calendar.{' '}
          <Button variant="danger" onClick={() => reset.mutate()} aria-busy={reset.isPending}>
            Make a new link
          </Button>{' '}
          <Button variant="text" onClick={() => setResetting(false)}>
            Keep this one
          </Button>
        </p>
      ) : (
        <p className={styles.reset}>
          <Button variant="text" onClick={() => setResetting(true)} disabled={!url}>
            Reset link
          </Button>
        </p>
      )}
      {(link.isError || reset.isError) && <p className={styles.error}>{problemMessage(link.error ?? reset.error)}</p>}
    </div>
  )
}

export function CalendarSection({ profileID }: { profileID: number }) {
  return <Subscribe profileID={profileID} />
}

export function AddToCalendar({ profileID }: { profileID: number }) {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button variant="text" onClick={() => setOpen(true)}>
        Add to your calendar
      </Button>
      <Slip open={open} onClose={() => setOpen(false)} title="Add Upcoming to your calendar">
        <SlipBody>{open && <Subscribe profileID={profileID} />}</SlipBody>
        <SlipFoot>
          <Button variant="primary" onClick={() => setOpen(false)}>
            Done
          </Button>
        </SlipFoot>
      </Slip>
    </>
  )
}
