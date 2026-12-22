/** Where the message of a failed request is shown on a form. */
export type FormError<Field extends string> = {
  /** Messages next to the field they are about. */
  byField: Partial<Record<Field, string>>
  /** A message about none of the fields on the form, or `null`. */
  general: string | null
}

/** Decides where an error is shown on a form that has `fields`, named as in the API. */
export function placeFormError<Field extends string>(
  error: ApiError | null,
  fields: readonly Field[],
): FormError<Field> {
  const byField: FormError<Field>['byField'] = {}
  if (!error) return { byField, general: null }

  const field = fields.find(name => name === error.field)
  if (!field) return { byField, general: error.message }
  byField[field] = error.message
  return { byField, general: null }
}
