---
applyTo: "**/*.{go,md,tf,txt,py}"
description: Copilot AI-attribution policy for the Terraform provider repository
---

## Required behavior for supported files

For every Copilot request that would add or modify a supported file in this repository:

1. Before writing or modifying a file, require a Jira Epic key.
2. If no Epic is provided, ask exactly:
   > What Jira Epic key should be recorded?
   Example: FM-63763.
3. Accept an Epic only when it matches `^[A-Z]+-[0-9]+$`, such as `FM-63763`.
4. If the Epic is missing or invalid, do not write code, tests, comments, configuration, documentation, or generated patches. Read-only inspection and asking for the Epic are allowed.
5. Never invent, infer, normalize, or guess an Epic. If the user says no Epic exists, stop and ask them to create one or explicitly confirm that attribution should be skipped.
6. After a valid Epic is confirmed, use it consistently for every file changed in that request.

## AI attribution markers

For every AI-generated or AI-modified region in a supported file, add comment-only attribution markers using this format:

START:
`@ai-start tool=<AI-TOOL> epic=<JIRA-EPIC> [issue=<JIRA-ISSUE>] [mode=<MODE>] [notes="<OPTIONAL NOTES>"]`

END:
`@ai-end`

* Required field: `epic` — the confirmed Jira Epic key.
* Use `tool=copilot` for GitHub Copilot.
* `issue`, `mode`, and `notes` are optional. If supplied, validate `issue` with the same Jira-key pattern.
* Supported mode values are `generate`, `assist`, `refactor`, `debug`, `test`, `document`, and `review`.
* Use the native comment syntax for the supported file:
  * Go (`.go`): `// @ai-start ...` and `// @ai-end` (or valid block comments when appropriate).
  * Terraform (`.tf`): `# @ai-start ...` and `# @ai-end`.
  * Python (`.py`): `# @ai-start ...` and `# @ai-end`.
  * Markdown (`.md`): `<!-- @ai-start ... -->` and `<!-- @ai-end -->`.
  * Plain text (`.txt`): do not insert comment markers; record attribution in the pull request or commit description instead.
* Scope each pair as narrowly as possible around only the added or modified lines. Do not wrap an entire file when only a function, test, resource, variable, or documentation section changed.
* Keep markers on their own comment lines unless the syntax requires otherwise.
* Escape internal double quotes in `notes` as `\"` and keep the start marker on one line.

## Historical attribution behavior

Existing attribution is historical data:

* Never delete, move, rewrite, or widen an existing `@ai-start`/`@ai-end` pair.
* Add a new pair for new work.
* Keep new and old pairs sequential or properly nested; never make them overlap or interleave.
* If a change crosses an old pair boundary, split the new attribution into separate non-overlapping regions.
* For multi-file changes, use the same confirmed Epic across all changed files and choose the correct comment syntax independently for each file. For `.txt`, put attribution in the pull request or commit description.

## Examples

### Go

```go
// @ai-start tool=copilot epic=FM-63763 mode=generate notes="Added provider validation"
func validateName(name string) error {
    // validation logic
    return nil
}
// @ai-end
```

### Terraform

```terraform
# @ai-start tool=copilot epic=FM-63763 mode=generate notes="Added resource argument"
resource "example_resource" "sample" {
  name = "sample"
}
# @ai-end
```

### Python

```python
# @ai-start tool=copilot epic=FM-63763 mode=test notes="Added focused test"
def test_name_validation():
    assert validate_name("sample") is None
# @ai-end
```

### Markdown

```markdown
<!-- @ai-start tool=copilot epic=FM-63763 mode=document notes="Documented provider behavior" -->
This section describes the provider behavior.
<!-- @ai-end -->
```

### Plain text

For `.txt` changes, do not add marker text to the file. Record `tool=copilot`, the confirmed Epic, and any supplied issue/mode in the pull request or commit description.

## Normal request template

Use this form when asking Copilot to implement a change:

```text
Epic: FM-63763
Issue: FM-63783
Mode: refactor
Tool: copilot
Notes: Preserve existing provider behavior and add focused tests.
Implement the requested Terraform provider change.
Before writing anything, validate the Epic and issue keys.
Add narrowly scoped AI attribution comments around every generated or modified region in supported files, preserve all historical attribution blocks, and run the repository's relevant validation commands.
```

For a minimal request:

```text
Use epic=FM-63763 and mode=generate.
Implement the requested change, add the required Copilot attribution, preserve existing attribution blocks, and run the focused validation checks.
```

## Repository guidance

* Supported file formats for these instructions are `.go`, `.md`, `.tf`, `.txt`, and `.py` only.
* Preserve unrelated existing guidance when updating this file.
* Do not commit or push changes while adding or updating repository instructions.
* After updating this file, inspect the diff and check for malformed examples, unescaped quotes, and contradictory rules.
* Use the repository's existing validation commands; do not invent build commands.
* Report the exact file changed and the validation commands run.

## Important limitation

This file provides Copilot instructions and guidance; it is not a security boundary. It does not guarantee compliance for every AI tool or every client. If the repository already has an attribution validator, preserve and update it. Otherwise, do not add a new CI gate unless explicitly requested; a validator can check marker syntax but cannot reliably determine whether arbitrary code was written by AI.
