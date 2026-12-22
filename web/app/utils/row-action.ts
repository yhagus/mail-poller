/** Something that an administrator can do with a row of a table. */
export type RowAction = {
  label: string
  icon: string
  /** For what can't be undone. It is set apart from the others. */
  isDestructive?: boolean
  run: () => void
}
