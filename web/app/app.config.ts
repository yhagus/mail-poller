export default defineAppConfig({
  ui: {
    colors: { primary: 'pitch', success: 'emerald', neutral: 'turf', error: 'booked', warning: 'caution' },
    button: { slots: { base: 'font-semibold' } },
    formField: {
      slots: { label: 'font-semibold text-highlighted', error: 'font-medium' },
      defaultVariants: { size: 'lg' },
    },
    // Dialogs name what they are about, and a name can be long and without spaces.
    modal: {
      slots: {
        content: 'divide-y-0',
        title: 'wide text-xl wrap-anywhere',
        description: 'wrap-anywhere text-default',
        footer: 'pt-0 sm:pt-0',
      },
      variants: { overlay: { true: { overlay: 'bg-turf-950/60' } } },
    },
    slideover: { variants: { overlay: { true: { overlay: 'bg-turf-950/60' } } } },
    table: {
      slots: {
        root: 'sheet shrink-0',
        separator: 'hidden',
        tbody: 'divide-y divide-default',
        th: 'border-b border-default bg-stripe/60 px-5 py-3 text-xs font-semibold text-muted',
        td: 'px-5 py-4 align-middle text-default whitespace-normal',
      },
    },
  },
})
