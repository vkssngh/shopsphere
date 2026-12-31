import { useState, type FormEvent } from 'react'

/** The loading and error state that every form needs. */
export function useSubmit(action: (form: FormData) => Promise<void>) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault() // no full page reload
    const form = new FormData(event.currentTarget)
    setBusy(true)
    setError('')
    try {
      await action(form)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Something went wrong')
    } finally {
      setBusy(false)
    }
  }

  return { error, busy, onSubmit }
}
