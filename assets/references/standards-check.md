# Standards check template

Write `.simple-factory/conversations/<slug>/standards-check.md` **after** implementing and
**before** `simple-factory submit code`. The CLI refuses `submit code` without this file.

Fill it for **this** diff only. Do not paste the full principles skill.

Resolve skill names from `.simple-factory/config.toml` `[standards]` (see `standards.md`) and
list the **resolved** names under `skills read:`.

```markdown
## Standards check

skills read: <principles-skill>, <testing-skill>
scope: matches plan (fast lane: matches approved problem.md), no drive-bys

### Principles (this diff)
- [ ] smallest change / YAGNI (or your principles skill’s equivalent)
- [ ] fail fast / fail loud where relevant
- [ ] no unrelated cleanup
notes: <none | one-line tradeoff>

### Testing
- [ ] bug → regression test added/updated | feature → new behavior covered | n/a
- [ ] tests run: <command> → pass | fail

### Out of scope noticed
- <none | one-liners for a later change>
```
