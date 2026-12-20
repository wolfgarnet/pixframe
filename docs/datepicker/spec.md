# Date pickers

Status: **all phases done**. Phases wait for confirmation.

## Goal
An app asks for dates by showing a month to click in, not a field to
type into: one date, a range of dates, or any number of dates. One
date is picked with a click. A range is picked with two clicks, and
the days between are marked while the mouse moves; a range or a set of
dates is kept only when the user confirms it. The month and the year
can be chosen directly, and the months can be stepped through with
buttons. The keys do everything the mouse does.

Every choice the picker makes for the app is an option with a default,
and the options are plain data, so a recipe can set them later (see
`docs/recipe/`, to come).

## Non-goals
- Times of day. A date is a day.
- Calendars other than the Gregorian, and names in other languages.
  The names are English, like the rest of the framework.
- Events or appointments on days. The picker only picks days; an app
  that wants a planner draws one.
- Dates relative to today ("last 7 days") as presets. See Later.

## Design notes

### One package
- `datepicker`: a calendar drawn by hand, as the table and the sheet
  are, so every day is its own to place, mark and test. It is shown in
  a modal or beneath a field, and works the same way in both.
- A day is a `time.Time` at midnight in `time.Local`. Values written as
  text use `time.DateOnly` ("2026-12-20"), as forms already do.

### Options
`datepicker.Options` is plain data with JSON names:

| Option | What it does | Default |
|---|---|---|
| `Mode` | `Single`, `Range` or `Multiple` | `Single` |
| `Title` | the modal's heading | "Pick a date", "Pick dates" |
| `Value` | the date, range or dates picked already | none |
| `Month` | the month shown first | the value's, else today's |
| `WeekStart` | the first day of a week | Monday |
| `Min`, `Max` | the first and last day that can be picked | none |
| `DisabledWeekdays` | weekdays that can't be picked | none |
| `DisabledDays` | single days that can't be picked | none |
| `WeekNumbers` | show ISO week numbers down the side | false |
| `Show` | `Modal`, or `Beneath` a rectangle the app gives | `Modal` |
| `MaxDays` | the most days a range or a set can have, 0 for any | 0 |

- `Disabled func(day time.Time) bool` adds the app's own rule. It is a
  Go function, so it can't be written in JSON; the two lists above are
  the forms of the rule that can.
- A day that can't be picked is drawn muted and struck out, and
  clicking it does nothing.

### The calendar
- **The header:** ‹, the month's name, the year, and ›. ‹ and › step a
  month back and forth.
- **The month and the year:** clicking the month's name shows the
  twelve months in a grid of 3 × 4, and clicking one goes to it.
  Clicking the year shows twelve years in the same grid, with ‹ and ›
  stepping twelve years at a time. Escape goes back to the days.
  Months and years outside `Min` and `Max` are muted.
- **The days:** six rows of seven days, so the grid's size never
  changes. Days of the months before and after are muted; clicking one
  goes to its month and picks it. Today is ringed.
- **The foot:** what is picked, in words ("Dec 3 – Dec 9 · 7 days",
  "4 days"), and the buttons: Today to show today's month, and, for
  ranges and sets, Clear, Cancel and Confirm.

### Picking
- **Single:** a click picks the day and closes the picker. There is no
  Confirm.
- **Range:**
  - The first click sets the start.
  - While the mouse moves, the days from the start to the day under
    the mouse are marked, in either direction, also across months
    stepped to with ‹ and ›.
  - The second click sets the end, and the range stays marked.
    Clicking the same day twice makes a range of one day.
  - A third click starts a new range.
  - Confirm keeps the range; it is enabled only once a range has both
    ends.
  - A range can't cross a day that can't be picked, or be longer than
    `MaxDays`. While the mouse is past such a day, the marks stop at
    the last day allowed and the foot says why.
- **Multiple:** a click adds a day or takes it away. Confirm keeps the
  days, sorted. Once `MaxDays` are picked, other days can't be added
  until one is taken away.
- Cancel, Escape, or a click outside closes the picker without
  changing anything. In a modal, a click outside does nothing.

### Keys
- ← → ↑ ↓ move the key mark a day or a week, into the next month when
  they leave this one.
- Page Up and Page Down step a month; with Shift, a year.
- Home and End go to the first and last day of the week.
- T goes to today.
- Enter or Space picks the marked day, the way a click on it would.
- Ctrl+Enter confirms; Escape cancels, or leaves the month or year grid.
- In a range, moving the key mark after the start marks the days up to
  it, the way the mouse does.

### What the app gets
- `OnPick(selection Selection)`. A `Selection` holds `Date` (Single),
  `First` and `Last` (Range), or `Dates` (Multiple), and `Text()`
  writes it as a form's value would be written ("2026-12-03 .. 2026-12-09"
  for a range, the same separator the filter uses).
- `Options.Cancelled()`, when the app needs to know of a cancel.
- `picker := datepicker.New(kit)`, registered once, and
  `picker.Open(options, onPick)` each time.

## Phases
- [x] **Phase 1 — The calendar, one date.** Days, the header with its
  buttons, the month and year grids, today, week start and week
  numbers, the days that can't be picked, the keys. `Single` in a
  modal. The example gets a Dates menu with Pick a date, which shows the day
  picked as a notice. Tests and a section in `GUIDE.md`.
- [x] **Phase 2 — Ranges and sets.** `Range` with the marks that follow
  the mouse and the keys, `Multiple` with its toggles, `MaxDays`, the
  foot's words, Clear, Cancel and Confirm. The example's Dates menu gets
  Pick a range and Pick dates.
- [x] **Phase 3 — Beneath a field.** `Show: Beneath`: a popup anchored
  under a rectangle the app gives, kept inside the window, closed by a
  click outside, as `dropdown` is.
- [x] **Phase 4 — In forms, sheets and filters.** A form's or a sheet's
  `Date` field gets a calendar button, and Alt+↓ opens the picker
  beneath it; typing still works. New form kinds `DateRange` and
  `Dates` with their getters on `Values`. The filter dialog's date
  range opens a `Range` picker. The example's form and Shop sheet use
  them.

## Decisions
- Every choice is an option, and the defaults are those planned: the
  week starts on Monday, there are no limits on days, and the picker
  is a modal (decided 2026-12-20).
- Options are plain data with JSON names, ready for recipes; the
  app's own rule for days that can't be picked is the one exception.
- Phase 1: a day is `datepicker.Date{Year, Month, Day}`, not a
  `time.Time`: no zone to slip a day, comparable with `==`, and written
  in JSON as "2026-12-20" (`time.Time` would write a whole timestamp).
  `Weekday` is ISO-numbered (Monday 1, Sunday 7) so that its zero is
  "left out" and the default can be Monday; in JSON it is a name.
  `Cancelled` is an option beside `Disabled`, both kept out of JSON.
  There is no package-level `Open(window, …)`: the picker is made and
  registered once, as every dialog is, and opened with
  `picker.Open(options, picked)`. `Mode`, `Show` and `MaxDays` come
  with the phases that use them. The grids keep a year of their own, so
  browsing years changes nothing until one is chosen, and Escape goes
  back to the days as they were; years opened from the months' grid go
  back to it. The years' grid shows twelve years from a multiple of
  twelve (2016 – 2027). The mouse moving over a day moves the key mark
  there, so the two never disagree; a day of another month marks
  without changing the month, so the grid doesn't jump under it. The
  wheel steps months. The line at the foot says the day marked in
  words, or why it can't be picked; the box is as wide as the longest
  line it can say, so it never changes width while open. ‹ › are drawn,
  not typed, as not every face has them. The example has a Dates menu
  (before Help): Pick a date, and Pick a delivery day (weekdays from
  today, not Christmas Day, week numbers), which opens on the last
  picked.

- Phase 2: `Options` gains `Mode` (named in JSON), `First`, `Last`,
  `Dates` and `MaxDays`; `Selection` gains `Mode`, `First`, `Last` and
  `Dates`. A range's text uses the filters' separator with no spaces,
  "2026-12-03..2026-12-09", as the filter writes it; a set's is joined
  by ", " until phase 4's form kind settles it. Escape closes one thing
  a press: the grids, then a range's first day, then the picker. Enter
  on a day after a range has both ends starts a new range; only
  Ctrl+Enter and Confirm keep one. Confirm with nothing to keep stays
  and says what's missing. A range's marks stop at the last day it can
  take in, and the foot says why ("A range can't take in 24 Dec 2026",
  "At most 14 days"); a pick past them is refused. The days inside a
  range are shaded the cell's full width, so it reads as one band; its
  ends and a set's days are filled as the day picked is. The example's
  Dates menu adds Pick a holiday (a range of up to 14 days) and Pick
  market days (a set, no Sundays), each opening on what was picked
  last.

- Phase 3: `Options` gains `Show` (named in JSON) and `Under func()
  image.Rectangle`, kept out of JSON as it is the window's layout, not
  data; asked each frame, so the picker follows what it hangs from.
  Shown beneath with nothing to hang from, as a recipe's JSON alone
  would give, it is a modal rather than nowhere. Beneath, it has no
  title unless the app gives one, and doesn't dim the window. It goes
  over what it hangs from only when it doesn't fit below and more fits
  above, as the dropdown's list does. A press outside cancels and tells
  `Cancelled`. The example's side pane has a Planted row in its Care
  section: a flat button reading the day, opening the picker beneath
  it, with no day after today.

- Phase 4: forms gain `DateRange` and `Dates`, with `Values.DateRange`
  and `Values.Dates` (as `time.Time`, as `Values.Date` already was).
  A form field and a sheet row gain `Calendar *datepicker.Options`: the
  picker's bounds and the rest, also checked when typed, so a day the
  calendar can't pick can't be typed either. Set on a field of another
  kind, it gives it a calendar of its mode and checks nothing: that is
  how the filter's date field, which takes open ranges, gets a range
  calendar without becoming a `DateRange`. The calendar takes the
  place of Browse's "…": a drawn calendar icon (`datepicker.DrawIcon`)
  in a square at the field's end; ctrl+o opens it too, and an app's
  own `Browse` goes first. The form and the sheet each make a picker
  and register it right over themselves. Sheets have the calendar on
  `Date` rows only: sheets have no range or set kinds. With the row's
  field open, the calendar starts from what is typed and a cancel
  leaves the field open; a pick closes it. A sheet made `From` a struct
  gets the calendar on its `time.Time` fields, with no options: a tag
  for them is left for when one is needed. The example's Find form
  (From, To) and Shop sheet (Opened) get calendars as they are; the
  Dates menu adds Plan a market, a form with a `DateRange` (at most 92
  days) and a `Dates` field (no Sundays, from today).

## Open questions
- Should Enter on a picked range's end also confirm it, rather than
  only Ctrl+Enter? Done: only Ctrl+Enter and Confirm, so a slip of
  Enter doesn't keep a range by mistake.
- Should Shift+click in `Multiple` add every day between the last
  click and this one? Left for Later.

## Later
- Presets beside the calendar: Today, Last 7 days, This month.
- Two months side by side for long ranges.
- Shift+click to add a run of days in `Multiple`.

## Revision history
- v1 (2026-12-20): planned.
- v2 (2026-12-20): phase 1 done.
- v3 (2026-12-20): phase 2 done.
- v4 (2026-12-20): phase 3 done.
- v5 (2026-12-20): phase 4 done.
