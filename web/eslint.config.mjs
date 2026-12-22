import withNuxt from './.nuxt/eslint.config.mjs'

export default withNuxt({
  files: ['tests/e2e/**/*.ts'],
  rules: {
    // Playwright wants "{}" as the first parameter of a fixture that uses no other fixture.
    'no-empty-pattern': ['error', { allowObjectPatternsAsParameters: true }],
  },
})
