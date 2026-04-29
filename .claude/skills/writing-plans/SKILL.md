---
name: writing-plans
description: Use when you have a spec or requirements for a multi-step task, before touching code
---

# Writing Plans

## Overview

Orchestrate the **planner** and **critic** subagents to produce a reviewed, saved implementation plan. You do not write the plan yourself — you dispatch agents and save the approved result.

**Announce at start:** "I'm using the writing-plans skill to create the implementation plan."

**Context:** This should be run in a dedicated worktree (created by the brainstorming skill).

**Approved plans are saved to:** `docs/plans/YYYY-MM-DD-<feature-name>.md`

---

## Step 1 — Gather the Spec

If the user has not provided a spec or clear requirements, ask:

> "Please share the spec, requirements, or description of what needs to be built."

Do not proceed without a spec.

---

## Step 2 — Dispatch the Planner Agent

Use the **Agent tool** with `subagent_type: "planner"` and pass:
- The full spec/requirements
- Any known constraints (tech stack, files that must not change, etc.)
- Today's date (for the plan filename)
- The target save path: `docs/plans/YYYY-MM-DD-<feature-name>.md`

The planner will produce a complete plan document including the plan header, file structure map, Task Prompts with six elements, and TDD steps.

---

## Step 3 — Dispatch the Critic Agent

Use the **Agent tool** with `subagent_type: "critic"` and pass:
- The full plan output from the planner
- The original spec (for spec-alignment checking)

The critic will check the plan against:
- Six-element Task Prompt completeness
- Step quality (no placeholders, actual code, exact commands)
- MECE decomposition, sequencing, and simplicity
- Spec alignment and scope creep

---

## Step 4 — Iterate Until Approved

If the critic returns **Issues Found**:
1. Extract the specific list of failures from the critic's output.
2. Re-dispatch the **planner agent** with the original spec plus the critic's exact failure list.
3. Re-dispatch the **critic agent** with the revised plan.
4. Repeat until the critic responds with `[REVIEW PASSED]`.

Do not proceed to Step 5 until `[REVIEW PASSED]` is received.

---

## Step 5 — Save the Approved Plan

Write the approved plan to:

```
docs/plans/YYYY-MM-DD-<feature-name>.md
```

Create the `docs/plans/` directory if it does not exist. Use today's date and a kebab-case feature name derived from the spec.

Confirm to the user: "Plan saved to `docs/plans/<filename>.md` and approved by critic."

---

## Step 6 — Execution Handoff

After saving, offer the user this choice:

> "Plan complete and saved to `docs/plans/<filename>.md`. Two execution options:
>
> **1. Subagent-Driven (recommended)** — A fresh subagent per task, with critic review between each task. Fast iteration, isolated context per task.
>
> **2. Inline Execution** — Execute tasks in this session using the executing-plans skill, with checkpoints for review.
>
> Which approach?"

**If Subagent-Driven chosen:**
- Use the `subagent-driven-development` skill.
- Fresh subagent per task + critic review after each.

**If Inline Execution chosen:**
- Use the `executing-plans` skill.
- Batch execution with checkpoints.
