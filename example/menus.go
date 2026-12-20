package main

import (
	"strings"

	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

// menuColumns are the columns of the menus shown as a tree.
var menuColumns = []table.Column{
	{Name: "Name", Kind: table.Text},
	{Name: "Key", Kind: table.Text},
	{Name: "Items", Kind: table.Integer},
}

// newMenuTree shows the example's own menus as a tree: a menu's items are
// made when it is first opened, an action with a key is marked, and
// Enter or a double click on an action runs it.
func (example *example) newMenuTree(kit widgets.Kit) *tree.Tree {
	shown := tree.New(kit, menuColumns)
	shown.Children = func(row *tree.Row) []*tree.Row {
		return example.menuRows(row.Value.([]menu.Item))
	}
	shown.OnActivate = func(row *tree.Row) {
		if run, ok := row.Value.(func()); ok {
			run()
			return
		}
		shown.Open(row, !shown.Opened(row))
	}
	var roots []*tree.Row
	for _, each := range example.menuList() {
		roots = append(roots, &tree.Row{
			Cells: []table.Cell{table.TextCell(strings.Replace(each.Name, "&", "", 1)), {}, table.IntegerCell(int64(countItems(each.Items)))},
			Lazy:  true,
			Value: each.Items,
		})
	}
	shown.SetRows(roots)
	return shown
}

// menuRows are a menu's items as rows; separators are left out.
func (example *example) menuRows(items []menu.Item) []*tree.Row {
	var rows []*tree.Row
	for _, item := range items {
		switch {
		case item.Name == "":
		case len(item.Items) > 0:
			rows = append(rows, &tree.Row{
				Cells: []table.Cell{table.TextCell(item.Name), {}, table.IntegerCell(int64(countItems(item.Items)))},
				Lazy:  true,
				Value: item.Items,
			})
		default:
			row := &tree.Row{Cells: []table.Cell{table.TextCell(item.Name), table.TextCell(item.Key), {}}, Value: item.Run}
			if item.Key != "" {
				row.Sign, row.Colour = "●", example.theme.Link
			}
			if item.Run == nil {
				row.Note = "does nothing"
			}
			rows = append(rows, row)
		}
	}
	return rows
}

// countItems is how many items a menu has, separators left out.
func countItems(items []menu.Item) int {
	count := 0
	for _, item := range items {
		if item.Name != "" {
			count++
		}
	}
	return count
}
