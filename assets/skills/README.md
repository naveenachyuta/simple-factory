# Bundled skills

Flat layout — each directory is a Cursor/Claude skill installed by `simple-factory load`.

```text
assets/skills/
  simple-factory*/          # gated workflow lanes
  simple-factory-verify/    # verification product (repro/regress/gates/acceptance)
  software-principles/       # default standards pack (roles remappable via [standards])
  software-testing/
  quality-gates/
  learn-new-repository/      # default onboarding skill
```

**Configurable components**

- Lane roles → `[skills]` (see `assets/references/pipeline-skills.md`) — swap intake, plan,
  review, etc.
- Standards roles → `[standards]` (see `assets/references/standards.md`) — principles / testing /
  quality_gates / onboarding.

Refresh default standards from an external skills repo: `just sync-skills`.
