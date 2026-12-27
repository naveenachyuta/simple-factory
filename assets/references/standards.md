# Standards skills (configurable)

The pipeline always applies four **roles**. The **skill directory names** are configurable so
repos can use house-rule skills with any name. Content inside those skills is up to the user;
the roles are not optional on plan / implement / review.

Read `.simple-factory/config.toml` `[standards]`:

| Role | Config key | Default skill name | When |
|---|---|---|---|
| Principles | `principles` | `software-principles` | plan, implement, review |
| Testing | `testing` | `software-testing` | plan, implement |
| Quality gates | `quality_gates` | `quality-gates` | implement/verify gates, review DoD |
| Onboarding | `onboarding` | `learn-new-repository` | Default for **learn** track (`[skills].learn` overrides) |

## Agent rule

1. Resolve names from config (missing key → use the default in the table).
2. **Read and apply** the principles / testing / quality_gates skills by those resolved names.
3. In `standards-check.md`, record the **resolved** names under `skills read:`.
4. Never skip a role because the skill was renamed. On the **ship** track, do not substitute
   the onboarding skill for plan/implement. On the **learn** track, use `[skills].learn` /
   onboarding instead of implement/PR (see `work-kinds.md`).

## Example custom config

```toml
[standards]
principles = "my-team-principles"
testing = "my-team-testing"
quality_gates = "my-team-quality-gates"
onboarding = "my-team-repo-onboard"
```

Put those skill folders where your harness loads skills (e.g. `.cursor/skills/<name>/SKILL.md`).
`simple-factory load` still installs the **default** bundled skills if missing; pointing
`[standards]` at your own names does not delete the defaults.
