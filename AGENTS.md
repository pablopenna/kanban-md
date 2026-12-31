This is a fork repo of https://github.com/antopolskiy/kanban-md

## Universal rules

- Use semantic commit messages:

  ```text
  feat: <short description>

  Explain the change in natural paragraphs without artificial line wrapping.
  - Use bullets when they improve readability.
  ```
- Guidelines for original project can be found in `AGENTS.md.original`. Check if
  opening a PR for the original repo.

- Each new feature or bugfix is created as a branch so creating a PR for the
  original project is easier. The commits will be merged to the main branch of this
  project either way as this fork will be used for personal projects. This way
  we do not depend on the main project merging our changes. Might be worth adding the 
  branch to the commit so we can track them back from main.
