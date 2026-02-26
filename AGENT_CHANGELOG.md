# Launcher Go Agent Notes

## Format Decision
- Use this file as `Markdown (.md)`.
- Reason: most AI agents parse headings/lists/keywords from Markdown more reliably than plain `.txt`.
- If needed, a `.txt` can be generated later from this file.

## Project Purpose
- Windows Go launcher API server for QED automation.
- Reads `launcher.ini`.
- Exposes HTTP APIs to start/login/exit QED by mouse+keyboard macro.

## Runtime Overview
- Config file: `launcher.ini`
- Main server file: `main.go`
- Default listen: `:8080`

## API Endpoints
- `GET /health`
  - Returns server health.
- `POST /run`
  - Launches QED if not running.
  - If credentials exist in JSON body, performs login macro.
  - If QED already running, skips startup wait and directly performs ad-continue + login path.
- `GET /run-test`
  - Runs with test credentials (`test_user` / `test_pw`).
- `POST /exit`
  - Performs exit macro sequence (menu -> practice end -> seat end -> confirm).

## /run Request Body Keys
- Supported credential aliases:
  - ID: `id`, `username`, `user`
  - Password: `password`, `pass`, `pw`

## Key Behavior Rules
- Coordinate mode is center-based for 1024x768 reference.
- If real display is bigger than 1024x768, coordinates are translated from screen center.
- Window activation by title is attempted before click steps.
- Ad continue can be key-based or click-based:
  - `ad_continue_with_key=true` => key send
  - `ad_continue_with_key=false` => click `any_screen_x/y`

## Exit Macro (Current Sequence)
1. `exit_menu_x`, `exit_menu_y`
2. `practice_end_x`, `practice_end_y`
3. `seat_end_x`, `seat_end_y`
4. `exit_confirm_x`, `exit_confirm_y`

Timing keys:
- `exit_window_wait_ms`
- `after_exit_menu_wait_ms`
- `after_practice_wait_ms`
- `after_seat_end_wait_ms`

## Main Files
- `main.go`
  - API server + macro engine + INI parsing + Windows input/window control.
- `launcher.ini`
  - Runtime config values for timings/coordinates/window titles/paths.
- `launcher_ini_guide.txt`
  - Human-readable Korean usage guide.

## Recent Major Changes (Summary)
- Added `POST /exit` API.
- Extended exit macro from 2-step to 4-step click sequence.
- Added new INI keys for exit step timings and coordinates.
- Kept backward compatibility for legacy keys:
  - `after_exit_click_wait_ms` maps to final exit confirm wait behavior.
  - `exit_button_x/y` maps to exit menu coordinates.
- Updated default/active `launcher.ini` with new exit sequence values.
- Set ad continue to click mode (`ad_continue_with_key=false`) in active config.
- Updated guide file in Korean.

## Build Notes
- Normal build:
  - `go build ./...`
- No-console build:
  - `go build -ldflags="-H=windowsgui" -o launcher_go_silent.exe .`

## Mandatory Update Rule (IMPORTANT)
- If any code/config/behavior is modified, the agent **MUST** append or update the change details in this file (`AGENT_CHANGELOG.md`) in the same task.
- Do not ship changes without updating this file.

## Suggested Change Log Entry Template
```
## Change: YYYY-MM-DD HH:MM
- Files:
  - path/to/file
- Reason:
  - why changed
- Behavior impact:
  - what changed at runtime
- Backward compatibility:
  - yes/no + details
- Validation:
  - build/test commands and result
```
