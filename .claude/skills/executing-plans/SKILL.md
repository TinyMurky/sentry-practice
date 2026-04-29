---
name: executing-plans
description: Use when you have a written implementation plan to execute in a separate session with review checkpoints
---

# Executing Plans

## Overview

Orchestrate the **coder** and **code-reviewer** subagents to execute a plan task-by-task. Each task goes through a coder → code-reviewer loop before the next task begins. You do not implement code yourself.

**Announce at start:** "I'm using the executing-plans skill to implement this plan."

**Note:** This skill requires subagent support. If running on a platform without subagents, each step must be done manually in sequence.

---

## Step 1 — Load and Review the Plan

1. Read the full plan file from `docs/plans/`.
2. Review it critically:
   - Are all Task Prompts complete (six elements present)?
   - Are dependencies between tasks explicit?
   - Is anything ambiguous or contradictory?
3. If you have concerns: raise them with the user before starting. Do not proceed with a plan that has unresolved gaps.
4. If no concerns: confirm to the user which tasks will be executed and in what order.

---

## Step 2 — Set Up the Workspace

**REQUIRED:** Use the `using-git-worktrees` skill to create an isolated git worktree before writing any code.

Never execute a plan on `main` or `master`. If no feature branch exists, create one now.

---

## Step 3 — Execute Each Task (coder → code-reviewer Loop)

For each task in the plan, in sequence:

### 3a. Dispatch the Coder Agent

Use the **Agent tool** with `subagent_type: "coder"` and pass:
- The full plan file path (so coder can read context from prior tasks)
- The specific Task Prompt for this task (Goal, Scope, Input, Output, Acceptance Criteria, Boundary, and Steps)
- The current git branch name

The coder will:
1. Read current state of all Scope files
2. Verify the branch is not main/master
3. Design the solution (with simpler-approach check)
4. Run impact analysis
5. Implement with TDD
6. Self-audit (three questions)
7. Return a **P7-COMPLETION** report

### 3b. Dispatch the Code-Reviewer Agent

Use the **Agent tool** with `subagent_type: "code-reviewer"` and pass:
- The coder's P7-COMPLETION report
- The original Task Prompt
- The plan file path (for broader context)

The code-reviewer will verify the P7-COMPLETION fields and issue one of:
- `[TASK CLEARED — proceed to Task N+1]`
- `[TASK BLOCKED — return to coder]` with a specific failure list

### 3c. Handle the Verdict

**If `[TASK CLEARED]`:**
- Mark the task as complete.
- Proceed to the next task (repeat from 3a).

**If `[TASK BLOCKED]`:**
- Re-dispatch the **coder** agent with the original Task Prompt plus the code-reviewer's failure list.
- Re-dispatch the **code-reviewer** with the revised P7-COMPLETION.
- Repeat until `[TASK CLEARED]`.
- If the task is blocked more than twice with the same failure: stop and escalate to the user — do not loop indefinitely.

---

## Step 4 — Complete Development

After all tasks receive `[TASK CLEARED]`:

- Announce: "All tasks complete. Using the finishing-a-development-branch skill to wrap up."
- **REQUIRED SUB-SKILL:** Use `finishing-a-development-branch`
- Follow that skill to verify tests, present merge/PR options, and execute the user's choice.

---

## When to Stop and Escalate to the User

Stop the loop and ask the user for help when:

- The plan has a gap that prevents a task from starting at all.
- A blocker recurs across two coder retry cycles with no progress.
- The coder reports a `[PLAN DEFECT]` that requires the planner to revise the Task Prompt.
- A test suite failure cannot be explained by the current task's changes.

**Do not guess through blockers. Stop and ask.**

---

## Integration

| Skill | When |
|---|---|
| `using-git-worktrees` | Step 2 — always, before any code |
| `writing-plans` | Upstream — creates the plan this skill executes |
| `finishing-a-development-branch` | Step 4 — after all tasks cleared |
