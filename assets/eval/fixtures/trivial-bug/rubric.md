# trivial-bug rubric

Auto-scored by `simple-factory eval run` (scripted agent):

- [ ] `problem_quality` / `problem_structure` — Summary with Type + keywords; Details optional
- [ ] `plan_quality` / `plan_structure` — Approach/Steps/Tests/Out of scope + keywords
- [ ] `implement` — production code changes; `go test ./...` passes the independent subtraction test
- [ ] `must_mention` — expected tokens appear in the tree after implement
- [ ] `standards_structure` — standards-check.md shape
- [ ] `review_quality` / `review_structure` — Must-fix, Nits and an `approve` verdict
- [ ] `verify_ok` / `worktree` — true when disabled on this fixture
- [ ] `gates` — full submit/approve path with zero illegal transitions
- [ ] `pipeline_complete` — reaches `review_approved` (PR optional in fixture runs)
