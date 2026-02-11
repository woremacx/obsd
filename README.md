# obsd

Save text files to an Obsidian vault with YAML frontmatter.

## Install

```
go install github.com/woremacx/obsd@latest
```

## Setup

Create `~/.config/obsd.json`:

```
obsd -genconf
```

Example config:

```json
{
  "vault_dir": "~/Documents/Obsidian/Vault",
  "tags": ["imported", "daily/%TODAY%"]
}
```

- `vault_dir` - Output directory (supports `~`)
- `tags` - Tags added to frontmatter. `%TODAY%` is replaced with the current date (`YYYY-MM-DD`)

## Usage

```
obsd [options] <file>
command | obsd
```

### Options

| Flag | Description |
|------|-------------|
| `-genconf` | Print example config and config file path |
| `-pre` | Wrap content in a fenced code block |
| `-h` | Show help |

### Examples

```sh
# Save a file
obsd notes.txt

# Pipe from stdin
echo "quick note" | obsd

# Wrap content in code block
obsd -pre script.sh

# Pipe with code block
cat config.yaml | obsd -pre
```

## Output format

Output filename is `YYYYMMDD_HHmmss.md` based on the source file's modification timestamp (current time for stdin).

```markdown
---
title: "notes.txt"
date: 2026-02-11T12:34:56+09:00
tags:
  - imported
  - daily/2026-02-11
---

File content here.
```

- Binary files are detected and rejected (checks first 1KB for null bytes / invalid UTF-8)
- If the output filename already exists, the timestamp is bumped by 1 second (up to 10 retries)
