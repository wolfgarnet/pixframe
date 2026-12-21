package pixframe

// Action is something a person can do, by name: in a menu, a command
// line or the help. Key is its key as the help writes it, or "" for none.
// An app lists the actions possible at the moment, so one that can't run
// now is left out rather than shown and refused.
type Action struct {
	Name string
	Key  string
	Run  func()
	// Applies says whether the action has something to do now, on what
	// the cursor is on: a context menu leaves out one that doesn't. Nil
	// is always.
	Applies func() bool
}

// Applicable says whether the action applies now: its Applies, or with
// none, yes.
func (action Action) Applicable() bool {
	return action.Applies == nil || action.Applies()
}
