import { pinyin } from 'pinyin-pro'

const han = /\p{Script=Han}/u
const readings = new Map<string, { spelling: string; initials: string }>()

function compactPinyin(value: string) {
  const key = value.normalize('NFKD').toLowerCase()
    .replace(/u\u0308/g, 'v')
    .replace(/\p{Mark}/gu, '')
    .replace(/[\s'’·-]+/g, '')
  return /^[a-z0-9]+$/.test(key) ? key : ''
}

export function pinyinMatcher(query: string) {
  const term = compactPinyin(query)
  return (name: string) => {
    if (!term || !han.test(name)) return false

    let reading = readings.get(name)
    if (!reading) {
      const syllables = pinyin(name, { type: 'array', toneType: 'none', nonZh: 'consecutive' })
        .map(compactPinyin)
        .filter(Boolean)
      reading = {
        spelling: syllables.join(''),
        initials: syllables.map(syllable => syllable.charAt(0)).join(''),
      }
      readings.set(name, reading)
    }

    return reading.spelling.includes(term) || reading.initials.includes(term)
  }
}
