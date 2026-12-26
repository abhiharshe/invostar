// Counter calculator: evaluates left to right as keys are pressed, like a till calculator.
// It is a scratch tool only; nothing here feeds cart or ledger amounts.

export type Operator = '+' | '-' | '*' | '/'

export interface CalculatorState {
  display: string
  total: number | null
  operator: Operator | null
  /** The next digit starts a new number. */
  fresh: boolean
}

export const ERROR = 'Error'
const MAX_DIGITS = 12

export const initialState = (): CalculatorState => ({ display: '0', total: null, operator: null, fresh: true })

/** 12 significant digits hides binary float noise such as 0.1 + 0.2 = 0.30000000000000004. */
const format = (n: number): string => (Number.isFinite(n) ? String(Number(n.toPrecision(MAX_DIGITS))) : ERROR)

function apply(a: number, operator: Operator, b: number): number {
  if (operator === '+') return a + b
  if (operator === '-') return a - b
  if (operator === '*') return a * b
  return a / b // division by zero is not finite, so it formats as an error
}

/** Keys: 0-9 . + - * / = % C (clear) and Backspace. */
export function press(state: CalculatorState, key: string): CalculatorState {
  if (key === 'C') return initialState()
  if (state.display === ERROR) return /^[0-9.]$/.test(key) ? press(initialState(), key) : state

  if (/^[0-9]$/.test(key)) {
    if (state.fresh) return { ...state, display: key, fresh: false }
    if (state.display.replace(/\D/g, '').length >= MAX_DIGITS) return state
    return { ...state, display: state.display === '0' ? key : state.display + key }
  }
  if (key === '.') {
    if (state.fresh) return { ...state, display: '0.', fresh: false }
    return state.display.includes('.') ? state : { ...state, display: `${state.display}.` }
  }
  if (key === 'Backspace') {
    if (state.fresh) return state
    const rest = state.display.slice(0, -1)
    return { ...state, display: rest === '' || rest === '-' ? '0' : rest }
  }

  const value = Number(state.display)
  if (key === '%') {
    // After + or - it is a share of the running total (200 + 10% = 220); otherwise a hundredth.
    const adding = state.operator === '+' || state.operator === '-'
    const share = adding && state.total !== null ? (state.total * value) / 100 : value / 100
    return { ...state, display: format(share), fresh: false }
  }
  if (key === '+' || key === '-' || key === '*' || key === '/' || key === '=') {
    // Pressing a second operator straight away only changes the operator.
    const pending = state.operator !== null && state.total !== null && !(state.fresh && key !== '=')
    const result = pending ? format(apply(state.total as number, state.operator as Operator, value)) : state.display
    if (result === ERROR || key === '=') return { display: result, total: null, operator: null, fresh: true }
    return { display: result, total: Number(result), operator: key, fresh: true }
  }
  return state
}
