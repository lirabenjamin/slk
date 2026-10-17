# File Attachment Preview — Design

Date: 2026-10-16
Status: Implemented

## Problem

`d` is the only way to look at a file attachment, and it writes every file to
the user's `download_dir` (default `~/Downloads`) before opening it. Reading a
short Markdown or log file shared in a thread leaves a copy behind and drops
the user out of the terminal.

## Goals

1. A `p` keybinding previews the selected message's file attachment.
2. Text and Markdown open in a scrollable read-only overlay drawn with the
   shared dialog chrome (`bubbles/chrome`, `bubbles/scrollbar`) and theme
   styles; Markdown gets light styling (headings, block quotes, fenced code).
3. PDF and HTML open in the OS default viewer (`DesktopService.Open`).
4. Preview downloads go to the cache (`<cache>/slk/previews/<file ID>/<name>`),
   never `download_dir`, and are reused on the next `p`.
5. Closing the overlay leaves pane focus, thread, selection and scroll as they
   were.
6. `d` is unchanged; inline images and their `O`/`v` preview are unchanged.
7. `e` in the overlay edits the file in the external editor and, after a
   confirm, posts the edited copy back to the message's thread.

## Non-goals

- Full Markdown rendering (tables, inline emphasis, links).
- Previewing Office documents, archives or other binary formats (`p` toasts
  and points at `d`).
- Evicting the preview cache; it lives with the rest of `~/.cache/slk`.
- Replacing or deleting the original Slack file. Slack has no in-place file
  edit, so an edit is a new upload and the original stays.

## Design

- **Port.** `core.FileService` gains `Preview(ctx, PreviewRequest)
  (PreviewFile, error)`. `cmd/slk` wires it to `filedl.Previewer`, which
  reuses `Downloader` for the authenticated fetch but writes under the cache
  root. `PreviewPath` keys the directory by Slack file ID (or a URL hash) and
  sanitizes the name, so neither can escape the cache. `ReadMax` reads the
  file's head back for the overlay, so `internal/ui` still does no I/O.
- **Classification** (`classifyPreview`): extension first, MIME second, since
  Slack labels many text formats `application/octet-stream`. `FileID` and
  `Mime` are now extracted for every attachment, not only images.
- **Key flow.** `p` mirrors `d`: one file dispatches `PreviewFileMsg`; several
  open the link picker with kind `"previews"`; an image-only message falls
  through to the image preview. `reducePreviewFiles` routes the message and
  the fetched result.
- **Overlay** (`internal/ui/filepreview`, `ModeFilePreview`). Shows the first
  1 MiB with a truncation trailer; files over 20 MB are not fetched. Content
  is sanitized (control characters including ESC replaced, CR/LF normalized,
  tabs expanded) and NUL bytes mark a file as binary. Keys follow the pager
  conventions used elsewhere: `j`/`k`, `PgDn`/`PgUp`/`Space`/`b`,
  `Ctrl+d`/`Ctrl+u`, `gg`/`G`, `Esc`/`q`. A click outside dismisses it. A
  fetch that completes after the user opened another modal does not stack on
  top of it.
- **Edit and post back** (`preview_edit.go`). `e` writes the raw bytes to a
  temp draft through `EditorService` (the same editor resolution and process
  handling as Ctrl+E), and reads it back when the editor exits. Unchanged, the
  overlay stays open. Changed, a confirm prompt offers to upload it through
  `FileService.Upload` under the original name to the target thread: the open
  thread in the thread pane, else the message's own thread (started if it has
  none). The upload's result is consumed by the confirm action, so it never
  reaches the compose box's `UploadResultMsg` handling. A failed upload
  re-raises the prompt as a retry so the edit is not lost; Cancel discards it.
  Truncated files (over 1 MiB) are not editable, since posting the head back
  would cut the file.
