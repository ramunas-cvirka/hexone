# Changelog

All notable changes to this project will be documented in this file.

Release notes extraction in CI expects release headings that begin with `## v...`.

## v0.1.0 - 2026-03-10

- Initial public release.
- Added tag-based GitHub Releases workflow with portable ZIP artifacts for Linux, macOS, and Windows.
- Portable ZIP layout includes the app binary and `protocols.yaml`.

## v0.2.0 - 2026-03-27
- Search bar inside the File/Hex mode (ctrl+f)
- Remote search feature allows searching inside huge files without downloading them in Hex mode
- File name coloring by extension and various other filters
- Viewing images (PNG,GIF,JPG) inside the viewer (F3)
- Various UI & navigation tweaks

## v0.3.0 - 2026-04-06
- Tabbing support everywhere - to walk through controls
- Smooth scrolling inside the viewer (F3)
- Function keys bar context-aware (hold ctrl or alt)
- Added shortcuts: to select all and all of the same type

## v0.4.0 - 2026-04-14
- PDF viewing — open and page through PDFs directly in the viewer with a scrollbar and keyboard navigation
- Syntax highlighting — code and log files are now highlighted in File mode
- File list auto-refreshes when the current directory changes on disk
- Free and total disk space shown at the bottom of each pane
- Various fixes & tweaks

## v0.5.0 - 2026-05-26
- Added rounded scrollbars throughout the app
- Improved streaming mode by discarding buffered data before it reaches the size limit
- Added multi-file RAR extraction with progress status
- Fixed associated app launching in cases where paths or arguments were handled incorrectly
- Added cancellable copy operations with transfer speed indication
- Added a small diff view when overwriting files during copy
- Improved Unix link handling and warmed up the viewer for faster initial loads
- Removed the default viewer mode setting
- Replaced the `F2` WIP behavior with custom commands, including a fixed-size command builder with 10 command slots

## v0.6.0 - 2026-06-15
- New integrated terminal drawer on `F12`, with `Shift+Tab` to jump between the terminal and file panes.
- Added terminal folder shortcuts for the left and right panes, including supported SSH sessions.

## v0.7.0 - 2026-06-28

- Added tabs to both file panes and the terminal drawer, with overflow controls.
- Added `Ctrl+N`, `Ctrl+X`, `Ctrl+Tab`, and `Ctrl+Shift+Tab` shortcuts for tab management.
- Added preview-first Multi-Rename with common transformations, collision checks, and local/SFTP support.
- Improved terminal selection, clipboard actions, buffer clearing, and pane-directory integration.
- Embedded FiraCode, Hack, JetBrainsMono, and Iosevka Nerd Font Mono, replacing Fira Code and Consolas.

## v0.8.0 - 2026-06-30

- Added optional completion sounds for long copy and archive extraction operations.
- Added a maximized Terminal mode with saved restore state.
- Added an Interface font setting for modals, menus, and tools.
- Improved font scaling support across interface surfaces.
- Improved Favorites and SSH setup layouts with a flatter look.
- Improved terminal key repeat, drag selection, and smooth scrolling behavior.
- Terminal now uses all available bottom space.
- Fixed SSH favorites opened in new tabs using the previous local pane path.

## v1.0.0 - 2026-07-13

- Rebuilt F5 Copy so directory contents are discovered and transferred concurrently instead of scanning the complete directory tree before copying begins. The new progress view reports discovered and copied files, the current item, transferred bytes, and transfer speed for local and SFTP operations.
- Rebuilt the PDF viewer as one continuously scrolling document with text selection and copying, clickable links, drag panning, zoom controls, page navigation, and an expandable table of contents for PDF outlines.
- Added whole-document PDF search and redesigned Find in File, Hex, and Cmd views to show matching snippets in a result list and jump directly to any selected match.
- Added fit-to-width startup, native-size centering, drag panning, keyboard navigation, and selectable zoom levels to image previews.
- Added dedicated settings for Full, Brief, and Other file-pane layouts, including live previews, per-column font weights, optional permission columns, responsive date/time formats, and filename color rules that can target files, directories, or both.
- Added separate text colors for the offset, byte, and ASCII sections of the hex viewer, a separate hex-selection color, and visual dividers between the three sections.
- Reworked Settings, Help, SSH Sessions, Custom Commands, Multi-Rename, and file-operation dialogs around the same flat, sectioned layout, and replaced the Settings color editor with an RGB honeycomb and tonal slider.
- Added a saved Word Wrap option for File and Cmd text views.
- Saved SSH passwords and private-key passphrases in Windows Credential Manager, macOS Keychain, or the Linux Secret Service instead of `hexone.yaml`.
- Changed Enter to open regular files with their system-associated application while continuing to open directories and archives inside Hexone.
- Added a Microsoft Store MSIX distribution. Store installations keep configuration and session data in the package's `LocalState` folder, while Windows portable builds continue to keep configuration beside `hexone.exe`.

## v1.1.0 - 2026-07-27

- File and Hex viewer modes now support editing. Changes can be saved or discarded. Hex mode accepts HEX and ASCII input. A selection can overwrite several bytes. Changed bytes are highlighted and saved in place.
- Redesigned the internal viewer. Separate File, Hex, and Cmd tabs share a persistent filename rail. The viewer now has its own function bar with viewer-specific actions.
- Added native desktop file clipboard integration and optional Trash / Recycle Bin deletion.
- Redesigned the file-pane tabs and current-directory line. Active tabs connect to the current-directory line through a notched frame. The line includes breadcrumbs, editable filters, and pane controls. Brief mode now sizes columns to their contents.
- Added terminal snippets with global, directory, and Git-repository scopes.
- Redesigned the Protocol Analyzer for clearer input, navigation, and decoding.

## v1.2.0 - 2026-08-17

- Added a built-in HTTP client with YAML-backed collections, environments, variable substitution, request authentication, formatted responses, and OS-secured secrets.
- Added rendered Markdown previews with headings, lists, tables, code blocks, selectable source text, and safe link handling.
- Unified Find across File, Hex, Cmd, and terminal views with keyboard-navigable contextual results. Improved terminal `Ctrl+C` and middle-click clipboard behavior.
- Greatly accelerated SFTP transfers, especially uploads, by pipelining remote I/O. Redesigned copy and move overwrite confirmations to preview multiple conflicts and source/destination differences.
- Improved viewer editing with automatic or configurable tabs/spaces indentation, reduced syntax-highlighting flicker, external file-size change detection, and UTF-8-aware Hex `Copy as Text`.
- Expanded terminal-to-pane SSH sync: no saved Hexone SSH setup or remote shell configuration is required; Hexone uses OpenSSH configuration and `ssh-agent`, queries the remote directory on demand, preserves or reuses server tabs, and multiplexes SFTP and commands over one connection.

## v1.3.0 - Unreleased

- Added a status bar along the bottom edge of each file pane: the filename of the item under the cursor with optional size, date, permissions, and owner/group columns anchored on the left, and the volume's free space with a percentage anchored on the right. Column widths never follow the cursor, long names compact like the grid's, marked rows switch the bar to a marked-selection summary, and fields drop in a fixed order when the pane is too narrow. A new Status bar tab in File panes settings turns it off, restricts it to Brief mode, selects the fields, picks the bar's date layout, and previews both modes live.
- Free and total disk space moved out of the floating badge over the opposite pane and into each pane's own status bar, so both panes now report the volume they are actually browsing. Turning the Free space field off restores the previous badge.
- Volume space is now measured in the background instead of during layout, so panes on slow or reconnecting SFTP servers no longer freeze the interface while free space is read, and a failed reading is retried on its own schedule rather than on every frame.
- The viewer now checks a file for outside changes in the background instead of during layout. Files opened over SFTP no longer stutter twice a second while scrolling. Dragging a selection past the edge now scrolls at a steady pace instead of pausing and jumping. Hex mode no longer pauses each time a newly scrolled-in chunk arrives.
- Opening a file on an SFTP server with F3 no longer freezes the interface while the server is asked whether the file can be viewed. The pane shows "opening <name>..." until the viewer appears. Opening now waits for two server round trips instead of up to six.
- Reduced memory use. A new window needs well under half the memory it did, a large text file a small fraction, and a PDF is read from disk in parts instead of being copied whole. Freed memory goes back to the system within seconds of closing a file or tab, and the PDF engine closes after a minute without use.
- Reduced processor use. An idle window no longer redraws to check folders and the open file for changes, the terminal draws unchanged output from a cache, and resizing with a terminal open is smoother. On macOS the shell's folder is now read from the system instead of by starting `lsof`.
- A PDF whose table of contents loops back on itself no longer hangs the viewer, and a PDF engine that fails to start is tried again on the next request.
- Pressing F4 while an outside change to the file is waiting to be shown now opens the editor on the new text.
- Added two color themes: Medium, cream text on golden brown, and Light, dark text on a warm yellow. Choose one in `Settings -> Colors -> Theme` or with `colors.theme` in `hexone.yaml`. Colors you set yourself stay as they are in every theme.
- Easier to read: hints, badges, quiet text and disabled items have more contrast, text printed by programs in the terminal is lightened when it would be hard to tell from the background, and menus, tooltips and find bars no longer let the text behind them show through.
- Dialogs, buttons, tabs, menus and scrollbars now look and behave the same everywhere.
- Links in the Markdown preview now open when clicked: web pages in the browser, and other documents, PDFs and pictures that the page links to with a relative path in the program your system has for them. Other files are left to the file panes.
