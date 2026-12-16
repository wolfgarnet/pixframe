package main

import (
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/sheet"
)

// shopRows are the shop's settings, one of each kind of row.
var shopRows = []sheet.Row{
	{Name: "name", Label: "Name", Value: "Fruit & Co", Required: true, Description: "What the shop is called on its signs"},
	{Name: "staff", Label: "Staff", Kind: sheet.Integer, Value: "4", Description: "How many work there"},
	{Name: "discount", Label: "Discount", Kind: sheet.Decimal, Value: "2.50", Hint: "0.00", Description: "Off every sale, in percent"},
	{Name: "opened", Label: "Opened", Kind: sheet.Date, Value: "2020-03-01", Description: "The day the shop first opened"},
	{Name: "code", Label: "Code", Kind: sheet.ID, Value: "fc-1", ReadOnly: true, Description: "How the books know the shop"},
	{Name: "currency", Label: "Currency", Kind: sheet.Choice, Value: "EUR", Choices: []string{"DKK", "EUR", "SEK"}, Description: "What prices are in"},
	{Name: "markets", Label: "Markets", Kind: sheet.Checklist, Value: form.JoinPicked("North", "Harbour"),
		Choices: []string{"North", "South", "Harbour"}, Description: "Where it has a stall"},
	{Name: "open", Label: "Open", Kind: sheet.Toggle, Value: sheet.Yes, Description: "Whether it is open today"},
}

// saveShop saves the shop's settings: an app writes them where it keeps
// its settings; the example only marks them saved.
func (example *example) saveShop() {
	example.shop.MarkSaved()
	example.window.Notices.Notify("Saved the shop settings")
}
