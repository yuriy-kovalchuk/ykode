# Skills

Skills are global Markdown instructions stored only in `$YKODE_HOME/skills` (by default
`~/.ykode/skills`). They are not stored in a project's `.ykode` folder. Every project opts in by
explicitly invoking a skill; ordinary prompts and the cached system prompt do not contain skill
metadata or bodies.

## Create a skill

Put a directory containing `SKILL.md` below `$YKODE_HOME/skills`, or put a standalone `.md` file
directly under that folder:

```text
$YKODE_HOME/skills/
├── release/
│   └── SKILL.md
└── review.md
```

Start the file with YAML frontmatter and then the Markdown instructions:

```markdown
---
name: release
description: Run the release checklist. Use when shipping or publishing a release.
---

# Release

Run the project's release checklist before publishing.
```

`description` is required and is limited to 1,024 characters. `name` is optional; when omitted,
ykode uses the parent directory for `SKILL.md` or the basename for a standalone file. Names use at
most 64 lowercase letters, numbers, and hyphens, without leading, trailing, or consecutive hyphens.
Other frontmatter fields are ignored. Only the Markdown body is loaded; ykode does not execute
scripts or grant access to other files in the skill folder.

Discovery is recursive. A directory containing `SKILL.md` is treated as one skill root and is not
descended into again. Hidden directories, `node_modules`, and symbolic links are skipped. Invalid
skills produce a startup warning and are skipped; when names collide, the first discovered skill is
kept and a warning is printed. The catalog is read at startup, so restart ykode after editing a
skill.

## Load one in a project

List the global catalog without loading any bodies:

```text
/skills
```

Invoke one by name, optionally followed by the user's request:

```text
/skill:release publish report.pdf
```

The selected body replaces `/skill:name` in the prompt sent to the model, with the arguments appended.
This works in the interactive screen and in `-p TASK`, `-p -`, and `--input FILE` task forms. An
unknown name or an empty invocation is reported instead of being sent as an ordinary prompt. While
a turn is running, an interactive skill invocation waits and is expanded when it joins the turn.

In the interactive screen, typing `/skill` or `/skill:` lists matching loaded skills and their
descriptions. Continue typing to narrow the list; tab completes the shared name, and a single match
leaves a space for arguments. `/skills` remains a separate command.

Skills are instructions, not plugins or MCP servers. File tools remain confined to `--root`; explicit
skill loading reads only the already-discovered global catalog.
