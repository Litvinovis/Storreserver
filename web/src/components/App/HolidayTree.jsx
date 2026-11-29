import { useEffect, useState } from 'react'
import styled, { keyframes } from 'styled-components'

export function isHolidayTreeSeason(date) {
  const month = date.getMonth()
  const day = date.getDate()
  return (month === 11 && day >= 20) || (month === 0 && day <= 15)
}

const twinkle = keyframes`
  0%, 100% { opacity: .5; }
  50% { opacity: 1; }
`

const Tree = styled.svg`
  position: fixed;
  right: max(12px, env(safe-area-inset-right));
  bottom: max(12px, env(safe-area-inset-bottom));
  width: clamp(52px, 9vw, 90px);
  height: auto;
  z-index: 4;
  pointer-events: none;

  @media (display-mode: standalone) {
    bottom: calc(98px + env(safe-area-inset-bottom));
  }

  .light {
    animation: ${twinkle} 2s ease-in-out infinite;
    animation-delay: var(--delay);
  }

  @media (prefers-reduced-motion: reduce) {
    .light {
      animation: none;
    }
  }
`

const lights = [
  [35, 39, '#ffe17b'],
  [49, 44, '#ff698a'],
  [24, 58, '#8de7ff'],
  [38, 64, '#ffe17b'],
  [55, 66, '#ff698a'],
  [14, 80, '#ffe17b'],
  [32, 86, '#ff698a'],
  [51, 88, '#8de7ff'],
  [67, 81, '#ffe17b'],
]

export default function HolidayTree() {
  const [visible, setVisible] = useState(() => isHolidayTreeSeason(new Date()))
  useEffect(() => {
    const timer = setInterval(() => setVisible(isHolidayTreeSeason(new Date())), 60000)
    return () => clearInterval(timer)
  }, [])

  if (!visible) return null
  return (
    <Tree viewBox='0 0 82 104' aria-hidden='true' focusable='false'>
      <rect fill='#995e40' x='34' y='86' width='13' height='14' rx='2' />
      <path d='M41 12 61 43H53L70 66H60L80 93H2L21 66H12L29 43H21Z' fill='#217957' stroke='#145840' strokeWidth='2' />
      <path d='M29 38Q39 47 54 43M19 57Q39 72 65 65M12 79Q40 96 70 80' fill='none' stroke='#97ca9e' strokeWidth='1.5' />
      <path d='m41 1 2.7 5.7 6.3.9-4.5 4.4 1 6.2-5.5-3-5.5 3 1-6.2L32 7.6l6.3-.9Z' fill='#ffd76f' />
      {lights.map(([x, y, color], index) => (
        <circle key={x} cx={x} cy={y} r='3' fill={color} className='light' style={{ '--delay': `${index * -0.22}s` }} />
      ))}
    </Tree>
  )
}
