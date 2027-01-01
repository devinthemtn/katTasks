# Changelog

## Unreleased

- Tasks with a `t:` date (`Renew passport t:2027-03-01`) are hidden until
  that day. The top of the window says how many are; `F` shows them, and
  `hide_future = false` under `[view]` turns this off. The calendar and agenda
  always show them.
- Type `t:fri`, `t:+3d` or `t:tomorrow`, as for `due:`.
- New search terms `t:future`, `t:any` and `t:none`.

## 2.7.0 (2026-12-31)

- Choose how dates are shown, typed, edited and searched: the new `[view]`
  setting `date_format` takes a pattern such as `"MM/DD/YYYY"` or
  `"D MMM YYYY"`, and the `date_format` command (press `:`) picks one with a
  preview, in katTasks and katTasks-gui. todo.txt still has `YYYY-MM-DD`.
- Type `note:` while adding or editing a task to link it to a katnotes note:
  pick one from the list, or type a title to create a new one. The note is
  created and linked when the task is saved.
- `o` opens the note the task under the cursor is linked to, and the footer
  says so on a linked task. In katTasks-gui, clicking a task's `⇄` opens it too.
- Adding a task that starts with `-` to a note works.

## 2.6.0 (2026-12-23)

- katTasks-gui says when there is a new release, and **Update now** on the
  help screen installs it on Windows (x86-64) and Linux; elsewhere it opens
  the release page. The new `[gui]` setting `check_updates = false` turns the
  daily check off.
- The Windows installer's last page offers to start katTasks.
- `enter` after a task ending in a word like "rep" or "due" ("Call the sales
  rep") saves it instead of completing the word to `rep:1d`; `tab` still
  completes it.

## 2.5.0 (2026-12-23)

- Repeating tasks are now written `rep:1w` instead of `rec:1w`, in the
  suggestions, help and docs. `rec:` still works, and tasks that have it keep
  it when they repeat.

## 2.4.0 (2026-12-14)

- New `[view]` settings `start` and `start_filter` choose what katTasks and
  katTasks-gui show when they open: a sidebar entry (`"notlinked"`,
  `"+Work"`, `"@phone"`, a saved search, …) and a search to start with.
- New search terms `linked:any` and `linked:none` match tasks linked or not
  linked to a katnotes note. Saving a search from **Linked to notes** or
  **Not linked to notes** now uses them instead of matching the text `kn:`.

## 2.3.2 (2026-12-13)

- If todo.txt can't be saved (a read-only folder, a full disk), the edit
  no longer stays in the list as if it had been saved, and it isn't added
  to the undo history.
- `katTasks remind -install` on Linux works with a `-config` or `-file`
  path that contains `%`.

## 2.3.1 (2026-12-12)

- Built with Go 1.26.12, which fixes four security issues in Go's `net/http`
  that reached katTasks-gui (GO-2026-7037, GO-2026-7049, GO-2026-7051,
  GO-2026-7052).

## 2.3.0 (2026-12-12)

- An alarm's notification has a **Stop** button. Pressing it, or closing
  the notification, stops the ringing instead of letting it ring for all of
  `alarms.ring`. On Windows it's a toast that stays up until you act on it.
  On Linux it needs notify-send 0.7.10 or later. On macOS it's an alert
  with a Stop button.
- Fixed: under WSL, alerts and alarms sent to Windows lost their text,
  sound and ring time on the way to PowerShell, so nothing showed or rang.
- Fixed: projects or contexts whose names differ only in case (`+Work`,
  `+work`) could swap places in the sidebar as you moved through it. They
  now keep a fixed order.

## 2.2.0 (2026-12-09)

- New `/alert` while adding or editing a task, in katTasks and katTasks-gui:
  a list of quick timers (5, 15, 30 min, 1 hour) and pomodoro timers (25 min
  focus, 5 and 15 min breaks, 50/10). Picking one sets an `alert:` that far
  from now. Type a number and press `enter` for that many minutes. It's a
  built-in script; your own `scripts/alert.lua` replaces it.
- New `alert:2026-12-09T1545` tag: a one-time alert at exactly that time,
  sent like an `at:` alert (notification and the short `[alerts]` sound, no
  `lead`) rather than ringing like an alarm. Shown as `🔔 15:45`, listed by
  `katTasks alerts`, and in `-json` output as `alert`.
- Typing `alert:` lists common lengths (5m … 2h) and says when the
  highlighted one would go off. Any length works: `alert:3h5m`, `alert:+20m`,
  `alert:90` (minutes), or `alert: 20m` with a space. It becomes the date and
  time when the task is saved, from the CLI's `add` too.
- `kat.choose` takes an optional `{typed = "…"}`: the user can type digits
  instead of picking a row.
- Saving a task in katTasks or katTasks-gui with a new `alert:` or `alarm:`
  that won't go off says why in the footer: alerts or alarms are off in the
  settings, `[alerts]` popup and sound are both off, or it's in the past.
  `katTasks add` notes it too when alerts are off.
- A task still open whose alarm or alert has gone off is outlined in the
  overdue color: a box around the row in katTasks-gui, a `│` at each end of
  it in katTasks. Its badge is bold overdue instead of faint.
- Scripts get `kat.now`, `kat.alarm_in("25m")` and `kat.alert_in("25m")`.
- `katTasks alarm +5 …` reads a bare number as minutes.

## 2.1.1 (2026-12-05)

- `kn:` and `note:` tags are drawn faded in the task list, so they don't
  stand out as much as the task text, in katTasks and katTasks-gui. The ⇄
  badge keeps its full color.
- `task install` rings the terminal bell when it finishes, whether it
  worked or failed.

## 2.1.0 (2026-11-30)

- **No project** in the sidebar, last under PROJECTS, lists the tasks that
  have no `+project`, in katTasks and katTasks-gui.
- New search terms `project:none` and `project:any`. Saving a search from
  **No project** saves `project:none`.
- **Not linked to notes** in the sidebar, below **Linked to notes**, lists
  the tasks that aren't linked to a katnotes note.

## 2.0.3 (2026-11-25)

- `-v` works as `-version` does, in `katTasks` and `katTasks-gui`.
- New `files.watch` setting: while open, katTasks and katTasks-gui recheck
  todo.txt this often (default `"3m"`) and reload it if another program
  changed it, keeping the cursor on its task. `false` turns it off. A change
  found while you're typing a task or have tasks selected waits for the next
  check. `katTasks -update-config` adds the setting to an existing file.
- `:sync` does the same check right away.
- In the add/edit popup, `←` `→` always move the cursor; they no longer get
  stuck on `+project`, `@context`, `due:` and similar words. `↑` `↓` choose a
  suggestion, and the list shows only while you type, so moving the cursor
  and pressing `enter` saves instead of completing.
- The add/edit box underlines the words it has a list or picker for
  (`+project`, `@context`, `due:`, `rec:`, `alarm:`, `at:`). `tab` anywhere
  on one lists what it could be instead and replaces the whole word.
- A long task wraps onto more lines of the add/edit box instead of
  scrolling sideways, in katTasks and katTasks-gui.

## 2.0.1 (2026-11-23)

- `task release` builds the Linux x86-64 and Windows release files locally
  into `bin/release-<version>/`, with checksums. It stops if the tree isn't
  clean, the GUI's build files aren't at the tag's version or this file has
  no section for it.
- `task bump-version V=x.y.z` sets the version the GUI's build files carry
  (Windows file properties, macOS About, Linux packages), which had been
  left behind.
- The README covers the katnotes integration and the release steps.

## 2.0.0 (2026-11-23)

Tasks can be linked to notes in
[katnotes](https://github.com/devinthemtn/katnotes), so finishing one in
either app finishes it in both. See "katnotes" in the README.

- A linked task carries `kn:<id>` and `note:<kind/id>` tags, drawn in the
  theme's new `link` color, and shows `⇄` beside its due date. Theme files
  that don't set `link` get it from their `base`.
- **Linked to notes** in the sidebar lists the linked tasks.
- `add_to_note` (`:add_to_note`) adds the task to a katnotes note, picked
  from a list you can search as you type.
- `open_note` (`:open_note`) opens the linked note: the katnotes terminal app
  from the terminal, katnotes-gui from katTasks-gui.
- New `[katnotes]` settings, `command` and `gui_command`, name the programs
  to run: a bare name is looked up on `$PATH`, or give a full path.

### Changed

- Completing a recurring (`rec:`) task that is linked leaves `kn:` and
  `note:` on the finished task, which is the one the note stands for. The
  next occurrence starts unlinked. Unlinked tasks recur as before, and
  nothing else in the 1.0 promise changed.

## 1.1.0 (2026-11-22)

- Text inside `{{ }}` in a task is drawn in the theme's new `highlight`
  color, in the terminal UI and the GUI. `{{` and `}}` may be several words
  apart. Theme files that don't set it get it from their `base`.

## 1.0.0 (2026-11-21)

### What 1.0 promises

From 1.0 on, these stay compatible until a 2.0. New things may be added
(commands, flags, settings, JSON fields, Lua functions), but nothing below
is renamed, removed or changed in meaning:

- **Commands and flags:** every command and alias in `katTasks -h`, and every
  flag it lists.
- **`-json` output:** the fields of tasks, of `alerts` and of change results.
  Fields may be added; scripts should ignore ones they don't know. The tests
  in `internal/cli/testdata/json` pin the format.
- **Settings:** every key in `config.toml`, as `katTasks -make-config` writes it.
- **Lua:** the `kat` table and task tables described in [SCRIPTING.md](SCRIPTING.md).
- **todo.txt tags:** what katTasks reads and writes (`due:`, `rec:`, `at:`,
  `alarm:`, `status:`, `progress:`, `pri:` on done tasks) keeps its meaning,
  so a todo.txt from 1.0 opens the same in every later 1.x.

### Changes that can break scripts

- **`-json`: a task's `raw` field is now `line`**, the name Lua already uses.
  Change `.raw` to `.line` in scripts that read it.
- **`-json`: `katTasks alert` reports `"action": "alert"`** instead of `"at"`.
  `alert` is now the command's main name; `at` still works as an alias.
- **Setup flags are hyphenated:** `-make-config`, `-update-config` and
  `-make-theme`. The old `-makeconfig`, `-updateconfig` and `-maketheme`
  still work, but help no longer lists them.

### New

- `:settings` opens the settings file in your editor, and `:config` opens
  the settings folder (themes, scripts); both re-read the settings when the
  editor closes. In the terminal and the desktop app.
- `task install` adds lowercase `kattasks` and `kattasks-gui` links next to
  the apps (skipped on case-insensitive filesystems, where they'd be the
  same file).
- katTasks is MIT-licensed; `LICENSE` is in every archive.

### Fixes

- **Saving is safe on a crash or power cut:** todo.txt and `config.toml` are
  synced to disk before they replace the old file, so a power cut can't leave
  an empty file. A symlinked todo.txt or `config.toml` stays a symlink.
- **Archiving can't duplicate tasks:** if todo.txt can't be saved, done.txt is
  put back as it was. Before, archiving again copied the tasks to done.txt
  twice. With `auto_archive`, a failed archive no longer shows tasks as done.
- **Two hangs:** a huge business-day recurrence (`rec:100000000b`) or
  `due:-Nb` froze the app, which counted the days one by one.
- A task with a header and no text (`x `, `(Z) `) now saves back unchanged,
  and a first line holding only a byte order mark no longer loads as an
  empty task.
- On Windows, opening the editor no longer gets a broken path.
- SCRIPTING.md said a task's `projects` and `contexts` come without their `+`
  and `@`. They come with them, and the "pick from projects" example no
  longer offers `++family`.

### Other

- CI runs the tests on Linux, macOS and Windows, on the newest Go and on the
  oldest supported one (1.24.2), plus `govulncheck` on both apps.
- Release builds use Go 1.26.11, with its security fixes. `go install` still
  works on Go 1.24 or newer.
- Many new tests and fuzz targets; the large ui and cli files are split up,
  and the terminal and desktop apps share one footer.
