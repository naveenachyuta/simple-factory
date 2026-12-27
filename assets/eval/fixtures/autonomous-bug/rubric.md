# autonomous-bug

Verifies autonomous mode (`ApprovalAgent` / `--agent-judgment`):
- Refuses `--fast` and `--waive-verify` without leaving artifacts behind
- Completes all gates through `review_approved` with zero illegal attempts
