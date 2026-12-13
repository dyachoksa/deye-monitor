# Contributing to Deye Monitor

Start with the [architecture](docs/deye-monitor-architecture.md) and [roadmap](docs/roadmap.md). The repository currently contains the design and project conventions. Build and test commands will arrive with the components they exercise.

## Propose a change

1. Describe the problem and the behavior you expect. Discuss changes to the telemetry model, D-Bus interface or hardware access before implementing them.
2. Keep each branch focused on one change. Follow the [development guidelines](docs/development-guidelines.md) and update any documentation affected by the change.
3. Run the relevant checks. For a bug fix, include a regression test or a reproducible simulator scenario when possible.
4. In the pull request, describe the user-visible result, checks run and any remaining uncertainty. For UI changes, include a screenshot when practical. Distinguish simulated results from observations on a physical inverter.

## Report a problem

Include the component, version, steps to reproduce, expected result and actual result. For telemetry issues, specify whether the source was simulated or live. Include the scenario or the inverter model and logger firmware when relevant.

Remove credentials, serial numbers, local addresses and personal information from logs, screenshots and sample data before sharing them.

## Commits and releases

Use [Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/) with a concise English summary. An optional scope identifies the component.

- `feat(simulator): add a grid recovery scenario`
- `fix(daemon): expire stale phase readings independently`
- `docs(cli): explain how to follow live readings`

Flag breaking changes with an exclamation mark after the type or scope, or a `BREAKING CHANGE:` footer. Describe the migration in the pull request.

Use [Semantic Versioning](https://semver.org/) for releases. Before the first release, create a changelog following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Summarize changes that matter to users and document any compatibility impact.
