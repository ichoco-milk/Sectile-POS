import svelte from 'eslint-plugin-svelte'
import { defineConfig } from 'eslint/config'
import ts from 'typescript-eslint'

// The boundaries are explained in docs/architecture.md. Each folder is flat, so an
// import that starts with ../ always leaves it, and has to use an alias instead.
const outside = {
  group: ['../*'],
  message: 'Import it through $contract, $features or $shared.',
}
const boundaries = (...patterns) => ({
  'no-restricted-imports': ['error', { patterns: [outside, ...patterns] }],
})

export default defineConfig(
  { ignores: ['dist', 'src/contract', 'test-results', 'playwright-report'] },
  ts.configs.recommended,
  svelte.configs.recommended,
  {
    files: ['**/*.svelte', '**/*.svelte.ts'],
    languageOptions: { parserOptions: { parser: ts.parser } },
  },
  {
    files: ['src/app/**', 'src/features/**'],
    rules: boundaries({
      group: ['$features/*/*'],
      message: "Import from the feature's index.ts, or export it there.",
    }),
  },
  {
    files: ['src/shared/**'],
    rules: boundaries({
      group: ['$features/*'],
      message: 'Shared code cannot depend on a feature.',
    }),
  },
)
