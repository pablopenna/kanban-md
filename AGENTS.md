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

- Create those branches from the original project's main branch, not from this
  fork's main, so PRs do not include the fork-only commits (AGENTS files, GitHub
  workflows, `mise.toml`...):

  ```bash
  # once per clone
  git remote add upstream https://github.com/antopolskiy/kanban-md.git

  git fetch --no-tags upstream main
  git switch --no-track -c feat/<name> upstream/main
  ```

  Before pushing, `git log upstream/main..HEAD` must list only the commits of the
  feature. Changes that only concern this fork are committed directly to its main.
