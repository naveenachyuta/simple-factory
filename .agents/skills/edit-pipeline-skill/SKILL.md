---
name: edit-pipeline-skill
description: >
  Workflow for editing simple-factory's embedded skills (assets/skills/) or references
  (assets/references/) while keeping CLI rules, wording contracts, vendor neutrality, and eval
  baselines in sync.
---

# edit-pipeline-skill

Use this skill whenever changing anything under `assets/skills/`, `assets/references/`, or
`assets/templates/`.

## Steps

1. **Capture a baseline** before editing:
   ```bash
   just build
   ./bin/simple-factory eval run --out eval/results/before.json
   ```
2. **Check every touched contract.** Skills and the CLI must agree on command names, flags,
   artifact filenames, and gate order:
   - State transitions & verify rules: `internal/state/state.go`, `internal/state/verify.go`
   - Wording contracts: `internal/eval/skills_test.go`
   - Cross-references: `assets/skills/simple-factory/SKILL.md`,
     `assets/skills/simple-factory-verify/SKILL.md`, `assets/references/work-kinds.md`,
     `assets/references/state-machine.md`, `assets/references/verify.md`
3. **Keep all embedded assets public and vendor-neutral.** Do not include company, internal
   tooling, or private repo names (`TestPublicAssetsStayVendorNeutral` checks `assets/`).
4. **Make the edit** and update any matching wording contract tests in
   `internal/eval/skills_test.go` if a rule intentionally changed.
5. **Verify no regression:**
   ```bash
   just check
   ./bin/simple-factory eval compare eval/results/before.json eval/results/latest.json
   ```
6. **Note real-agent testing in the PR.** The scripted eval suite proves CLI and artifact
   compatibility, not LLM compliance — state how the wording change was tested with a real agent.
