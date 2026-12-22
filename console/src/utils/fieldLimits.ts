// Match PostgreSQL varchar and Go's rune count, including supplementary characters.
export const nameCount = {
  max: 255,
  show: true,
  strategy: (text: string) => Array.from(text).length,
  exceedFormatter: (text: string) => Array.from(text).slice(0, 255).join('')
}
