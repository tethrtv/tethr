import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { type ReactNode, useRef, useState } from 'react'
import { api, problemMessage } from '../api/client'
import type { components } from '../api/schema'
import { Button } from '../components/Button'
import { Anyone, ByHand, FillsItself, FromImport, Household, OnlyYou } from '../components/Drawings'
import { Field } from '../components/Field'
import { useWatching } from '../components/Shell'
import { SlipBody, SlipFoot } from '../components/Slip'
import { genres } from '../facts'
import own from './List.module.css'
import styles from './Lists.module.css'
import { goesOutside } from './MyLists'
import page from './NewList.module.css'
import type { RuleSearch } from './RuleList'

type List = components['schemas']['List']
type Privacy = List['privacy']
type ItemRef = components['schemas']['ItemRef']
type Facts = components['schemas']['TitleFacts']

export type NewListStep = 'kind' | 'name' | 'who' | 'start'
type Kind = 'hand' | 'rule' | 'import'

export type ForTitle = { ref: ItemRef; name: string; type: 'movie' | 'show'; facts?: Facts }

export const newListHeading = (step: NewListStep) =>
  ({ kind: 'New list', name: 'What’s it called?', who: 'Who can see it?', start: 'Where should the rule start?' })[step]

type Start = { label: string; search: RuleSearch }

export function startsFrom(t: ForTitle): Start[] {
  const f = t.facts
  const plural = t.type === 'movie' ? 'films' : 'shows'
  const kind = t.type
  return [
    ...(f?.studios ?? []).map((c) => ({ label: `Everything from ${c.name}`, search: { studio: c.wikidata } })),
    ...(f?.networks ?? []).map((c) => ({ label: `Everything on ${c.name}`, search: { network: c.wikidata } })),
    ...(f?.type_flags?.includes('anime')
      ? [{ label: 'Anime', search: { type: 'anime' } }]
      : f?.type_flags?.includes('animated')
        ? [{ label: `Animated ${plural}`, search: { kind, type: 'animated' } }]
        : []),
    ...(f?.genres ?? []).slice(0, 3).map((g) => ({ label: `${genres([g])} ${plural}`, search: { kind, genre: g } })),
  ]
}

const hints: Record<Exclude<Kind, 'import'>, string> = {
  hand: 'Films to watch with Dad, a franchise in story order, the best of 2026.',
  rule: 'Pixar in release order, comedies under 100 minutes, anime I haven’t seen.',
}

export function NewListSteps({
  step,
  onStep,
  title,
  onMade,
  onCancel,
}: {
  step: NewListStep
  onStep: (s: NewListStep) => void
  title?: ForTitle
  onMade: (l: List) => void
  onCancel: () => void
}) {
  const { profile } = useWatching()
  const navigate = useNavigate()
  const queries = useQueryClient()
  const [kind, setKind] = useState<Kind>()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [privacy, setPrivacy] = useState<Privacy>('private')
  const [start, setStart] = useState<number>()
  const outside = goesOutside(profile.kind)
  const starts = title ? startsFrom(title) : []

  const made = useRef<List>(undefined)

  const make = useMutation({
    mutationFn: async () => {
      const params = { query: { profile_id: profile.id } }
      let data = made.current
      if (!data) {
        const created = await api.POST('/v1/lists', {
          params,
          body: { name: name.trim(), description: description.trim() || undefined, privacy },
        })
        if (created.error) throw created.error
        data = created.data
        made.current = data
        queries.invalidateQueries({ queryKey: ['lists', profile.id] })
      }
      if (title) {
        const added = await api.POST('/v1/lists/{id}/items', {
          params: { ...params, path: { id: data.id } },
          body: { items: [{ item: title.ref }] },
        })
        if (added.error)
          throw new Error(`Made ${data.name}, but couldn’t add this to it. ${problemMessage(added.error)}`)
      }
      return data
    },
    onSuccess: (l) => {
      queries.invalidateQueries({ queryKey: ['lists', profile.id] })
      onMade(l)
    },
  })

  const toRules = (from?: RuleSearch) =>
    navigate({
      to: '/lists/rule',
      search: { ...from, name: name.trim(), description: description.trim() || undefined, privacy },
    })

  if (step === 'name') {
    return (
      <>
        <SlipBody>
          <form
            id="new-list"
            className={own.form}
            onSubmit={(e) => {
              e.preventDefault()
              if (name.trim()) onStep('who')
            }}
          >
            <Field
              label="Name"
              value={name}
              onChange={setName}
              maxLength={100}
              required
              autoFocus
              hint={kind === 'rule' ? hints.rule : hints.hand}
            />
            <Field
              label="Description, if you want one"
              value={description}
              onChange={setDescription}
              maxLength={1000}
              hint="A line or two about what’s on it and why."
            />
          </form>
        </SlipBody>
        <SlipFoot>
          <Button variant="primary" type="submit" form="new-list" disabled={!name.trim()}>
            Next
          </Button>
          <Button variant="text" onClick={() => onStep('kind')}>
            Back
          </Button>
        </SlipFoot>
      </>
    )
  }

  if (step === 'who') {
    const next = () => {
      if (kind === 'hand') make.mutate()
      else if (starts.length) onStep('start')
      else toRules()
    }
    return (
      <>
        <SlipBody>
          <fieldset className={page.choices}>
            <legend className={styles.hidden}>Who can see it</legend>
            <Choice
              name="privacy"
              checked={privacy === 'private'}
              onChange={() => setPrivacy('private')}
              drawing={<OnlyYou played={privacy === 'private'} />}
              small
              title="Only you"
            >
              Nobody else sees it, not even the household.
            </Choice>
            <Choice
              name="privacy"
              checked={privacy === 'household'}
              onChange={() => setPrivacy('household')}
              drawing={<Household played={privacy === 'household'} />}
              small
              title="The household"
            >
              Everyone on your account can see it from their own profile.
            </Choice>
            {outside && (
              <Choice
                name="privacy"
                checked={privacy === 'public'}
                onChange={() => setPrivacy('public')}
                drawing={<Anyone played={privacy === 'public'} />}
                small
                title="Anyone"
              >
                It turns up when people browse lists, and they can follow it.
              </Choice>
            )}
          </fieldset>
          {outside ? (
            <div className={privacy === 'public' ? `${own.reveal} ${own.revealed}` : own.reveal}>
              <p className={own.warning}>
                Anyone can see its notes and your username. If your profile is public, they see your name too.
              </p>
            </div>
          ) : (
            <p className={styles.small}>Kids and guest profiles keep their lists inside the household.</p>
          )}
          <p className={styles.small}>You can change this later.</p>
          {make.isError && <p className={styles.error}>{problemMessage(make.error)}</p>}
        </SlipBody>
        <SlipFoot>
          <Button variant="primary" onClick={next} disabled={make.isPending}>
            {kind === 'hand' ? 'Make the list' : starts.length ? 'Next' : 'Choose the rule'}
          </Button>
          <Button variant="text" onClick={() => onStep('name')}>
            Back
          </Button>
        </SlipFoot>
      </>
    )
  }

  if (step === 'start') {
    const picked = start === undefined ? undefined : starts[start]
    return (
      <>
        <SlipBody>
          <p className={styles.quiet}>
            Pick one to begin with. You can add to it or change it on the next page, and see what matches as you go.
          </p>
          <fieldset className={page.choices}>
            <legend className={styles.hidden}>Where the rule starts</legend>
            {starts.map((s, i) => (
              <Choice key={s.label} name="start" checked={start === i} onChange={() => setStart(i)} title={s.label} />
            ))}
            <Choice name="start" checked={start === -1} onChange={() => setStart(-1)} title="Start from nothing" />
          </fieldset>
        </SlipBody>
        <SlipFoot>
          <Button variant="primary" onClick={() => toRules(picked?.search)} disabled={start === undefined}>
            Choose the rule
          </Button>
          <Button variant="text" onClick={() => onStep('who')}>
            Back
          </Button>
        </SlipFoot>
      </>
    )
  }

  return (
    <>
      <SlipBody>
        <fieldset className={page.choices}>
          <legend className={styles.hidden}>What kind of list</legend>
          <Choice
            name="kind"
            checked={kind === 'hand'}
            onChange={() => setKind('hand')}
            drawing={<ByHand played={kind === 'hand'} />}
            title="By hand"
          >
            {title
              ? `Starts with ${title.name}. You add the rest and put them in whatever order you like.`
              : 'You choose what goes on it and put it in whatever order you like.'}
          </Choice>
          <Choice
            name="kind"
            checked={kind === 'rule'}
            onChange={() => setKind('rule')}
            drawing={<FillsItself played={kind === 'rule'} />}
            title="Fills itself"
          >
            {title
              ? `Set a rule, like everything from the same studio, and Tethr keeps it up to date as new ${title.type === 'movie' ? 'films' : 'shows'} come in.`
              : 'Set a rule, like everything from Pixar, and Tethr keeps it up to date as new things come in.'}
          </Choice>
          {!title && (
            <Choice
              name="kind"
              checked={kind === 'import'}
              onChange={() => setKind('import')}
              drawing={<FromImport played={kind === 'import'} />}
              title="From an import"
            >
              Bring lists over from Letterboxd, MDBList or the export file from your old tracker.
            </Choice>
          )}
        </fieldset>
      </SlipBody>
      <SlipFoot>
        <Button
          variant="primary"
          disabled={!kind}
          onClick={() => (kind === 'import' ? navigate({ to: '/import' }) : onStep('name'))}
        >
          {kind === 'import' ? 'Go to Import' : 'Next'}
        </Button>
        <Button variant="text" onClick={onCancel}>
          {title ? 'Back' : 'Cancel'}
        </Button>
      </SlipFoot>
    </>
  )
}

function Choice({
  name,
  checked,
  onChange,
  drawing,
  small,
  title,
  children,
}: {
  name: string
  checked: boolean
  onChange: () => void
  drawing?: ReactNode
  small?: boolean
  title: string
  children?: ReactNode
}) {
  const cls = [page.choice, checked && page.chosen, drawing && (small ? page.withSmall : page.withDrawing)]
  return (
    <label className={cls.filter(Boolean).join(' ')}>
      <input type="radio" name={name} checked={checked} onChange={onChange} />
      {drawing && <span className={page.art}>{drawing}</span>}
      <span>
        <span className={page.name}>{title}</span>
        {children && <span className={page.says}>{children}</span>}
      </span>
    </label>
  )
}
