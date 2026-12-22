# Skills

A skill is a Markdown file of instructions that you load into a prompt when you want it. ykode ships
none; yours live in `~/.ykode/skills` and work in every project.

## Use one

```text
/skills                              list them
/skill:release publish version 1.2   load one, with a request
```

`tab` completes the name. The skill's text replaces `/skill:name` in your message and your request
follows it. This also works with `-p` and `--input`. The model never sees a skill you did not load.

## Write one

Use a folder with a `SKILL.md`, or a single `.md` file:

```text
~/.ykode/skills/
├── release/
│   └── SKILL.md
└── review.md
```

```markdown
---
name: release
description: Run the release checklist.
---

Run the project's release checklist before publishing.
```

- `description` is required, up to 1,024 characters.
- `name` is optional and defaults to the folder or file name: up to 64 lowercase letters, numbers and
  single hyphens.
- Only the text is loaded. Scripts and other files in the folder are not run or read.
- Restart ykode after changing a skill. Invalid or duplicate skills are skipped with a warning; hidden
  folders, `node_modules` and symbolic links are ignored.
