import { useMutation } from '@tanstack/react-query'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { problemMessage } from '../../api/client'
import { Button } from '../../components/Button'
import { Slip, SlipBody, SlipFoot } from '../../components/Slip'
import { type CopyDetails, formats } from '../../library'
import styles from '../Library.module.css'
import lists from '../Lists.module.css'

export const resolutions: { value: NonNullable<CopyDetails['resolution']>; label: string }[] = [
  { value: 'uhd_4k', label: '4K' },
  { value: 'hd_1080p', label: '1080p' },
  { value: 'hd_720p', label: '720p' },
  { value: 'sd_576i', label: 'SD (PAL)' },
  { value: 'sd_480i', label: 'SD (NTSC)' },
]

export function CopySlip({
  open,
  onClose,
  title,
  initial,
  save,
  lead,
}: {
  open: boolean
  onClose: () => void
  title: string
  initial?: CopyDetails
  save: (details: CopyDetails) => Promise<void>
  lead?: ReactNode
}) {
  const [details, setDetails] = useState<CopyDetails>(initial ?? { media_type: 'bluray' })
  const was = useRef(open)
  const saving = useMutation({ mutationFn: () => save(details), onSuccess: onClose })
  const reset = saving.reset
  useEffect(() => {
    if (open && !was.current) {
      setDetails(initial ?? { media_type: 'bluray' })
      reset()
    }
    was.current = open
  }, [open, initial, reset])
  const set = (change: Partial<CopyDetails>) => setDetails({ ...details, ...change })
  const tick = (on: boolean, change: Partial<CopyDetails>, off: Partial<CopyDetails>) => set(on ? change : off)
  return (
    <Slip open={open} onClose={onClose} title={title}>
      <form
        onSubmit={(ev) => {
          ev.preventDefault()
          saving.mutate()
        }}
      >
        <SlipBody>
          <div className={styles.copyForm}>
            {lead}
            <fieldset className={lists.options}>
              <legend className={lists.faint}>Format</legend>
              {formats.slice(0, 4).map((f) => (
                <label
                  key={f.value}
                  className={f.value === details.media_type ? `${lists.option} ${lists.chosen}` : lists.option}
                >
                  <input
                    type="radio"
                    name="media"
                    checked={f.value === details.media_type}
                    onChange={() =>
                      set(
                        f.value === 'vhs'
                          ? { media_type: f.value, resolution: undefined, hdr: undefined, audio: undefined }
                          : f.value === 'dvd'
                            ? { media_type: f.value, resolution: undefined, hdr: undefined }
                            : { media_type: f.value },
                      )
                    }
                  />
                  {f.label}
                </label>
              ))}
            </fieldset>
            {details.media_type !== 'vhs' && details.media_type !== 'dvd' && (
              <fieldset className={lists.options}>
                <legend className={lists.faint}>Picture</legend>
                {resolutions.slice(0, 3).map((r) => (
                  <label
                    key={r.value}
                    className={r.value === details.resolution ? `${lists.option} ${lists.chosen}` : lists.option}
                  >
                    <input
                      type="radio"
                      name="resolution"
                      checked={r.value === details.resolution}
                      onChange={() => set({ resolution: r.value })}
                    />
                    {r.label}
                  </label>
                ))}
              </fieldset>
            )}
            <div className={styles.ticks}>
              <label>
                <input
                  type="checkbox"
                  checked={details.hdr === 'dolby_vision'}
                  onChange={(ev) => tick(ev.target.checked, { hdr: 'dolby_vision' }, { hdr: undefined })}
                />
                Dolby Vision
              </label>
              <label>
                <input
                  type="checkbox"
                  checked={details.hdr === 'hdr10' || details.hdr === 'hdr10_plus'}
                  onChange={(ev) => tick(ev.target.checked, { hdr: 'hdr10' }, { hdr: undefined })}
                />
                HDR10
              </label>
              <label>
                <input
                  type="checkbox"
                  checked={details.audio === 'dolby_atmos' || details.audio === 'dolby_digital_plus_atmos'}
                  onChange={(ev) => tick(ev.target.checked, { audio: 'dolby_atmos' }, { audio: undefined })}
                />
                Atmos
              </label>
              <label>
                <input
                  type="checkbox"
                  checked={!!details['3d']}
                  onChange={(ev) => set({ '3d': ev.target.checked || undefined })}
                />
                3D
              </label>
            </div>
            {saving.isError && <p className={lists.error}>{problemMessage(saving.error)}</p>}
          </div>
        </SlipBody>
        <SlipFoot>
          <Button variant="primary" type="submit" disabled={saving.isPending}>
            Put it on the shelf
          </Button>
          <Button variant="text" type="button" onClick={onClose}>
            Never mind
          </Button>
        </SlipFoot>
      </form>
    </Slip>
  )
}
