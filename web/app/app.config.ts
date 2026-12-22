export default defineAppConfig({
  ui: {
    colors: { primary: 'blue', neutral: 'slate' },
    // Dialogs name what they are about, and a name can be long and without spaces.
    modal: { slots: { title: 'wrap-anywhere', description: 'wrap-anywhere' } },
  },
})
