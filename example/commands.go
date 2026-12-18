package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/palette"
	"github.com/wolfgarnet/pixframe/widgets"
)

// makeCommands makes the command line: the menus' actions, as they are
// now, the fruit as a source of its own, and a pick of a basket.
func (example *example) makeCommands(kit widgets.Kit) {
	example.baskets = map[string]string{}
	example.commands = command.New(kit, example.window, command.Options{
		Actions: func() []pixframe.Action {
			// The fruit have a section of their own: not their submenu too.
			actions := slices.DeleteFunc(menu.Actions(example.menuList()), func(action pixframe.Action) bool {
				return strings.HasPrefix(action.Name, "Fruit: ")
			})
			return append(actions, pixframe.Action{Name: "Move the fruit picked to a basket…", Run: example.pickBasket})
		},
		Placeholder: "Find an action or a fruit — Enter runs it, Escape closes",
		Sources:     []command.Source{example.fruitSource()},
	})
	// Added last, it lies over everything.
	example.commands.Register()
}

// fruitSource lists the fruit that match what is typed; one run is picked,
// and remembered by its name.
func (example *example) fruitSource() command.Source {
	entry := func(name string) command.Entry {
		return command.Entry{
			Label:  name,
			Recent: "fruit:" + name,
			Detail: fmt.Sprintf("Picks the %s, as the list does", name),
			Run: func() {
				example.list.SetSelectedEntry(name)
				example.showPicked()
			},
		}
	}
	names := func() []string {
		var all []string
		for _, entry := range example.list.Entries() {
			all = append(all, entry.(string))
		}
		return all
	}
	return command.Source{
		Name: "Fruit",
		Entries: func(query string) []command.Entry {
			if query == "" {
				return nil // only for what is typed
			}
			var found []command.Entry
			for _, name := range names() {
				if _, positions, ok := palette.Match(query, name); ok {
					one := entry(name)
					one.Positions = positions
					found = append(found, one)
				}
			}
			return found
		},
		Recall: func(key string) (command.Entry, bool) {
			for _, name := range names() {
				if key == "fruit:"+name {
					return entry(name), true
				}
			}
			return command.Entry{}, false
		},
	}
}

// pickBasket asks in the command line for the basket the fruit picked
// goes in: one of the baskets so far, or a new one by the name typed.
func (example *example) pickBasket() {
	picked, _ := example.list.SelectedEntry().(string)
	if picked == "" {
		example.window.Notices.Notify("No fruit picked to move")
		return
	}
	heading := "Move the " + picked + " to…"
	if from := example.baskets[picked]; from != "" {
		heading = "Move the " + picked + " from " + from + " to…"
	}
	example.commands.Pick(&command.Pick{
		Heading: heading,
		Entries: func(typed string) []command.Entry { return example.basketEntries(picked, typed) },
	})
}

// basketEntries are the baskets that match typed, and a new basket by
// the name typed when none has it.
func (example *example) basketEntries(fruit string, typed string) []command.Entry {
	move := func(basket string) func() {
		return func() {
			example.baskets[fruit] = basket
			example.window.Notices.Notify("The " + fruit + " is in the " + basket)
		}
	}
	baskets := []string{"Left basket", "Right basket"}
	for _, basket := range example.baskets {
		if !slices.Contains(baskets, basket) {
			baskets = append(baskets, basket)
		}
	}
	var found []command.Entry
	taken := false
	for _, basket := range baskets {
		if basket == example.baskets[fruit] {
			continue
		}
		if _, positions, ok := palette.Match(typed, basket); ok {
			found = append(found, command.Entry{Label: basket, Positions: positions, Run: move(basket)})
		}
		taken = taken || basket == typed
	}
	if typed != "" && !taken {
		found = append(found, command.Entry{Label: "New basket: " + typed, Run: move(typed)})
	}
	return found
}
