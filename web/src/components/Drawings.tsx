import styles from './Drawings.module.css'

type Props = { played: boolean }

const cls = (played: boolean) => (played ? `${styles.drawing} ${styles.played}` : styles.drawing)

export function ByHand({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 120 84" aria-hidden="true">
      <g className={`${styles.lines} ${styles.draw}`}>
        <path pathLength={1} d="M22 10q-2-4 3-4l70 1q5 0 5 5l-1 62q0 5-5 5l-69-1q-5 0-5-5z" className={styles.paper} />
        <path pathLength={1} d="M32 24h6v6h-6zM32 40h6v6h-6zM32 56h6v6h-6z" className={styles.thin} />
        <path pathLength={1} d="M33 27l2 2l3-4M33 43l2 2l3-4" className={styles.thin} />
        <path pathLength={1} d="M46 27h38M46 43h30" />
      </g>
      <path pathLength={1} d="M46 59h34" className={`${styles.lines} ${styles.writing}`} />
      <g className={`${styles.lines} ${styles.pencil}`}>
        <path d="M80 59l6-14l22-18l6 7l-22 18z" className={styles.paper} />
        <path d="M80 59l6-14l6 7z" className={styles.lead} />
        <path d="M102 32l6 7" className={styles.thin} />
      </g>
    </svg>
  )
}

export function FillsItself({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 120 84" aria-hidden="true">
      <g className={`${styles.lines} ${styles.draw}`}>
        <path pathLength={1} d="M30 20h60l-22 20v8h-16v-8z" className={styles.paper} />
        <path pathLength={1} d="M38 66h44M38 74h44" className={styles.thin} />
      </g>
      <rect x="33" y="22" width="54" height="6" rx="1" className={styles.band} />
      <g className={`${styles.lines} ${styles.fall}`}>
        <rect x="40" y="2" width="10" height="13" rx="1" className={styles.paper} />
        <rect x="55" y="2" width="10" height="13" rx="1" className={styles.paper} />
        <rect x="70" y="2" width="10" height="13" rx="1" className={styles.paper} />
      </g>
      <path pathLength={1} d="M38 58h44" className={`${styles.lines} ${styles.thin} ${styles.writing}`} />
    </svg>
  )
}

export function FromImport({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 120 84" aria-hidden="true">
      <g className={`${styles.lines} ${styles.draw}`}>
        <path pathLength={1} d="M74 14q0-4 4-4l26 1q4 0 4 4l-1 56q0 4-4 4l-26-1q-4 0-4-4z" className={styles.paper} />
        <path pathLength={1} d="M80 24h20M80 34h16M80 44h20" className={styles.thin} />
      </g>
      <g className={`${styles.lines} ${styles.carry}`}>
        <rect x="28" y="34" width="14" height="19" rx="1" className={styles.paper} />
      </g>
      <g className={`${styles.lines} ${styles.draw}`}>
        <path pathLength={1} d="M14 48h44v28h-44z" className={styles.paper} />
        <path pathLength={1} d="M14 48l-8-10M58 48l8-10" />
        <path pathLength={1} d="M30 62h12" className={styles.thin} />
      </g>
    </svg>
  )
}

export function OnlyYou({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 64 48" aria-hidden="true">
      <g className={`${styles.lines} ${styles.small}`}>
        <path d="M14 6h30q4 0 4 4v30q0 4-4 4h-30z" className={styles.paper} />
        <path d="M20 6v38" className={styles.thin} />
        <path d="M44 20h8v10h-8" className={styles.paper} />
        <path d="M50 30v-7a4 4 0 0 0-8 0" className={styles.shackle} />
      </g>
    </svg>
  )
}

export function Household({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 64 48" aria-hidden="true">
      <g className={`${styles.lines} ${styles.small}`}>
        <path d="M12 22l20-16l20 16v22h-40z" className={styles.paper} />
        <rect x="21" y="24" width="9" height="8" className={styles.window} />
        <rect x="35" y="24" width="9" height="8" className={styles.window} />
        <path d="M29 44v-8h7v8" className={styles.thin} />
      </g>
    </svg>
  )
}

export function Anyone({ played }: Props) {
  return (
    <svg className={cls(played)} viewBox="0 0 64 48" aria-hidden="true">
      <g className={`${styles.lines} ${styles.small}`}>
        <path d="M8 6h48v28h-48z" className={styles.paper} />
        <path d="M16 34v10M48 34v10" />
        <g className={styles.pinned}>
          <path d="M24 12h16v18h-16z" className={styles.paper} />
          <path d="M28 20h8M28 25h6" className={styles.thin} />
          <circle cx="32" cy="12" r="2.5" className={styles.pin} />
        </g>
      </g>
    </svg>
  )
}
