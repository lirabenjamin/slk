# Keybindings

| Key | Mode | Action |
|---|---|---|
| `j` / `k` | Normal | Move down/up in channel list or messages |
| `h` / `l` | Normal | Switch focus between panels |
| `Tab` / `Shift+Tab` | Normal | Cycle focus |
| `Enter` | Normal (sidebar) | Open selected channel, or toggle a section header |
| `Space` | Normal (sidebar) | Toggle the selected section header (collapse/expand) |
| `Alt+k` / `Alt+Up` | Normal (sidebar) | Move the selected channel up within its section (saved across restarts) |
| `Alt+j` / `Alt+Down` | Normal (sidebar) | Move the selected channel down within its section (saved across restarts) |
| `:resetorder` | Normal | Clear the manual sidebar order for the active workspace |
| `Enter` | Normal (message) | Open thread |
| `i` | Normal | Enter insert mode |
| `Esc` | Insert / Command | Return to normal mode |
| `Enter` | Insert | Send message |
| `Shift+Enter` | Insert | Newline |
| `Ctrl+V` | Insert | Smart paste — image / file path / text (use `Ctrl+V`, not the terminal's `Ctrl+Shift+V`) |
| `Ctrl+U` | Insert | Clear compose (text + pending attachments) |
| `Ctrl+E` | Insert | Edit the draft in `$VISUAL` / `$EDITOR` (or `compose.editor`) |
| `Ctrl+O` | Insert (thread) | Toggle "also send to channel" for the next thread reply |
| `Alt+Enter` | Insert (thread) | Send thread reply and broadcast to channel (one-shot) |
| `Ctrl+U` / `Ctrl+D` | Normal | Half-page up / down |
| `Up` | Insert | Previous line; on the first line, jump to start of message |
| `Down` | Insert | Next line; on the last line, jump to end of message |
| `gg` / `G` | Normal | Jump to top / bottom |
| `/` | Normal | Search in channel (vim-style; searches cached history of the current channel) |
| `n` / `N` | Normal | Next / previous search match (wraps) |
| `a` / `A` | Normal | Jump to next / previous unread channel (wraps) |
| `Ctrl+h` / `Ctrl+l` | Normal | Navigate back / forward through visited channels, returning to the message you were reading when you left (`Ctrl+k` also works) |
| `Esc` | Normal (search active) | Clear active search |
| `m{a-z}` | Normal (message) | Set a session mark on the selected message — lost when slk exits |
| `m{A-Z}` | Normal (message) | Set a persistent mark — survives a restart |
| `'{letter}` / `` `{letter} `` | Normal | Jump to a mark: opens the channel, loads history if needed, opens the thread and selects the reply |
| `''` / ` `` ` | Normal | Back-jump to where you jumped from; press again to return |
| `:marks` | Normal | List every mark in the workspace with its channel and message preview |
| `:delmarks abc` | Normal | Delete marks by letter (`:delmarks a b c` works too) |
| `Backspace` | Marks overlay | Delete the selected mark |
| `Ctrl+f` | Any | Search workspace (Slack server-side; supports modifiers like `from:@user`, `in:#channel`, `before:YYYY-MM-DD`) |
| `Ctrl+b` | Any | Toggle sidebar |
| `W` | Normal | Toggle the workspace rail (the strip of workspace tiles on the far left); `1`–`9` and `:ws` still switch workspaces while it is hidden. Start hidden with `hide_workspace_rail = true` |
| `Ctrl+]` | Any | Toggle thread panel |
| `Ctrl+a` | Normal | Toggle the Activity view (mentions, thread replies, reactions, DMs) |
| `:activity` | Normal | Open the Activity view |
| `Enter` | Normal (activity) | Open the selected Activity item and mark it read |
| `u` | Normal (activity) | Toggle the Activity view's unread-only filter |
| `H` | Normal (threads) | Hide or show closed threads (threads whose parent carries your ❤ reaction). Start hidden with `hide_closed_threads = true` |
| `U` | Normal (activity) | Toggle the selected Activity item read/unread |
| `Ctrl+t` / `Ctrl+p` | Any | Fuzzy channel finder |
| `:ws` | Normal | Workspace picker |
| `1`–`9` | Normal | Jump to workspace N |
| `r` | Normal (message) | Open reaction picker |
| `R` | Normal (message) | Quick-toggle existing reactions |
| `E` | Normal (message) | Edit your own message |
| `D` | Normal (message) | Delete your own message (with confirmation) |
| `U` | Normal (message) | Mark selected message and everything newer as unread |
| `S` | Normal (thread) | Save thread to markdown file (`~/.local/share/slk/exports/` or `$XDG_DATA_HOME/slk/exports/`) |
| `y` | Normal (message) | Copy message text |
| `Y` / `C` | Normal (message) | Copy message permalink |
| `F` | Normal (message / thread) | Forward selected message using the channel finder; Enter sends, Esc cancels |
| `d` | Normal (message) | Download the file attachment to `download_dir` and open it (picker when there are several) |
| `p` | Normal (message) | Preview the file attachment without saving it to `download_dir`: text and Markdown in a scrollable overlay, PDF and HTML in the OS default viewer (picker when there are several; image-only messages open the image preview) |
| `j` / `k` / `↓` / `↑` | File preview | Scroll one line |
| `PgDn` / `Space` · `PgUp` / `b` | File preview | Scroll one page |
| `Ctrl+d` / `Ctrl+u` | File preview | Scroll half a page |
| `gg` / `Home` · `G` / `End` | File preview | Jump to top / bottom |
| `e` | File preview | Edit the file in `$VISUAL` / `$EDITOR` (as `Ctrl+E`); if it changed, confirm to post the edited copy to the message's thread as a new attachment (the original stays) |
| `Esc` / `q` | File preview | Close and return to the same message |
| `O` / `v` | Normal (message) | Open full-screen image preview |
| `Esc` / `q` | Preview | Close preview |
| `Enter` | Preview | Open in system image viewer |
| `h` / `←` | Preview | Previous image (when message has multiple) |
| `l` / `→` | Preview | Next image (when message has multiple) |
| Click | Any (on image) | Open full-screen preview |
| `Ctrl+y` | Any | Switch theme |
| `Alt+y` / `Alt+Shift+y` | Normal | Next / previous theme (wraps; saved per workspace) |
| `Ctrl+s` | Any | Set status (Active / Away / DND snooze) |
| `q` | Normal | Quit (with confirmation) |
| `Q` | Normal | Quit immediately |
| `Ctrl+c` | Any | Quit (with confirmation) |

Custom keybinding overrides are on the roadmap — see [[Tradeoffs and Non-Goals|Tradeoffs-and-Non-Goals]].
