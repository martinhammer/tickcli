# Changelog

## [Unreleased]

### Added
- Goals that wait until they're met (requires a Tickbuddy with `goalsUntilMet`): their sentence, overdue and late states, and `--needed` lists overdue goals
- `status` lists `goalsUntilMet` among the features an older server lacks
- Goals of 1 day in total on number tracks read "in total per day"
- Package `tickbuddy`: `PeriodUntilMet`, `GoalOverdue`, `GoalReachedLate`, `GoalStats.NeedsTick`, `ThisPeriodText` and `FeatureGoalsUntilMet`

### Changed
- Package `tickbuddy`: goal writes send `period.type` to a Tickbuddy with `goalsUntilMet`; an older one gets the same requests as before

## [0.3.1] - 2026-12-14

### Changed
- Goal texts follow Tickbuddy 3.3.1

## [0.3.0] - 2026-12-10

Goals (requires Tickbuddy 3.3.0 or later).

- `goals` lists every track with a goal and how it stands today, worded as Tickbuddy's Today; `--needed` keeps the goals that still need a tick today, `--needed-at-start` those that needed one when the day began. `goals <track>` shows the current goal, the open period and the earlier goals with their results.
- The today view shows each goal track's goal line, always the real today's; it reads stats only when a listed track has a goal. Plain and `--json` output are unchanged.
- `stats <track>` adds the Goal section: the goal, the periods met, the current and longest goal streak. Plain output adds `goal`, `goalState`, `periodsMet`, `periodsEvaluated`, `goalCurrent` and `longestGoalStreak`; `--json` adds `goals` as Tickbuddy answers it. The label column is 2 characters wider.
- `tracks` shows the goal under the track (`--json` adds `goal` on tracks that have one); `week` marks a goal track with `◎`, bold when it needs a tick today.
- `status` lists `goals` among the features an older server lacks.
- `add`, and an append with `--force-duplicate`, are now retried safely on a Tickbuddy with `idempotencyKey`, which `status` lists when missing.
- Package `tickbuddy`: `Goal`, `GoalVersion`, `GoalStats`, `Track.Goal`, `Stats.Goals`, `Track.GoalReadable`, the goal calls (`Goals`, `CreateGoal`, `AddGoalVersion`, `FixGoalVersion`, `EndGoalVersion`, `DeleteGoalVersion`), the goal texts (`GoalSentence`, `GoalLine`, `GoalSummary`, …, checked against Tickbuddy's shared fixture), `ErrGoalNotFound`, `Error.Reason`, and an `Idempotency-Key` on every write that isn't safe to repeat.

## [0.2.0] - 2026-11-22

Number and choice tracks (requires Tickbuddy 3.2.0 or later).

- `set` writes a number track (`tickcli set Run 10.4`, `-1.5` where the track allows negative values) or a choice track (`tickcli set "Mum's mood" happy`, or `'#2'` for the second option); `""` clears the day. The server rounds a number to the track's decimal places.
- Every view shows number and choice days: a number at its track's decimal places with its unit (`10.4 km`, without the unit when piped), a choice's label. `--json` gives a number's stored value exactly, with `unit`, and a choice's place with its `label`.
- `--numeric` shows choice options by their place and yes/no days as `1` and `0`.
- `tracks` shows each number's unit and decimal places and each choice's options under the track; `--json` adds them on those types.
- `stats` includes number and choice tracks, counting days with an entry.
- Piped, a day without a value on a track of a type this Tickcli doesn't know is now an empty field instead of `null`.
- `status` lists `numberTracks` and `choiceTracks` among the features an older server lacks.
- Package `tickbuddy`: `Decimal`, `SetNumber`, `SetChoice`, `ClearValue`, `ResolveOption`, `RenameOption`, and `CreateTrack` with `TrackSettings`. `Track.KnownType` is now `Track.Known`, `Stats.MaxValue` and `MinValue` are `Value`s, and `Stats` asks for every type (`includeAllTypes`).

## [0.1.0] - 2026-10-22

First release.

- `help` and `help <command>`.
- `login` to sign in via Nextcloud Login Flow v2 or `--paste` to enter you app password.
- Credentials come from the `TICKBUDDY_*` environment variables, the system keychain, or a file encrypted with `systemd-creds` or a machine-id key.
- `tracks`, `ticks`, `week`, `stats`, and `export` to read.
- `tick`, `untick`, `set` and `add` to write with optional `--note`  or `--append-note`.
- `note` and `notes` set, append to, delete and list notes.
- Pretty, plain (piped) and `--json` output; fixed exit codes 0 to 6.
- The Go package `tickbuddy`, shared with TickLLMe.