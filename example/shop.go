package main

import (
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/sheet"
)

// shopRows are the shop's settings, one of each kind of row.
var shopRows = []sheet.Row{
	{Name: "name", Label: "Name", Value: "Fruit & Co", Required: true, Description: "What the shop is called on its signs"},
	{Name: "staff", Label: "Staff", Kind: sheet.Integer, Value: "4", Min: 1, Max: 500, Description: "How many work there"},
	{Name: "discount", Label: "Discount", Kind: sheet.Slider, Value: "2.5", Min: 0, Max: 50, Step: 0.5,
		Description: "Off every sale, in percent"},
	{Name: "vat", Label: "VAT", Kind: sheet.Decimal, Min: 0, Max: 100, Inherits: &sheet.Inherited{From: "Country", Value: "25"},
		Description: "The tax on a sale, in percent"},
	{Name: "delivery", Label: "Delivery", Kind: sheet.Duration, Fallback: "1h", Description: "How long a delivery takes"},
	{Name: "sign", Label: "Sign", Kind: sheet.Colour, Value: "#c0392b", Description: "The colour of the shop's signs"},
	{Name: "opened", Label: "Opened", Kind: sheet.Date, Value: "2020-03-01", Description: "The day the shop first opened"},
	{Name: "code", Label: "Code", Kind: sheet.ID, Value: "fc-1", ReadOnly: true, Description: "How the books know the shop"},
	{Name: "currency", Label: "Currency", Kind: sheet.Choice, Value: "EUR", Choices: []string{"DKK", "EUR", "SEK"}, Description: "What prices are in"},
	{Name: "days", Label: "Days", Kind: sheet.Checklist, Value: form.JoinPicked("Mon", "Tue", "Wed", "Thu", "Fri"),
		Choices: []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, Description: "The days it opens"},
	{Name: "open", Label: "Open", Kind: sheet.Toggle, Value: sheet.Yes, Description: "Whether it is open today"},
	{Name: "contact", Label: "Contact", Kind: sheet.Group, Description: "How customers reach the shop", Rows: []sheet.Row{
		{Name: "phone", Label: "Phone", Value: "+45 12 34 56 78"},
		{Name: "email", Label: "Email", Hint: "shop@example.com"},
		{Name: "footer", Label: "Receipt", Fallback: "Thank you!", Description: "The line at a receipt's foot"},
	}},
	{Name: "markets", Label: "Markets", Kind: sheet.List, Open: true, Description: "Where it has a stall",
		Rows:     []sheet.Row{market("North", "Aarhus", "2"), market("Harbour", "Aalborg", "1")},
		Template: marketTemplate("", "", ""),
		ItemLabel: func(item form.Values) string {
			if item["name"] == "" {
				return ""
			}
			return "Market · " + item["name"]
		}},
}

// marketTemplate are a market's rows.
func marketTemplate(name string, city string, stalls string) []sheet.Row {
	return []sheet.Row{
		{Name: "name", Label: "Name", Value: name, Required: true, Description: "What the market is called"},
		{Name: "city", Label: "City", Value: city},
		{Name: "stalls", Label: "Stalls", Kind: sheet.Integer, Value: stalls, Hint: "1", Description: "How many stalls the shop has there"},
	}
}

// market is a market the shop has stalls at.
func market(name string, city string, stalls string) sheet.Row {
	return sheet.Row{Rows: marketTemplate(name, city, stalls)}
}

// saveShop saves the shop's settings: an app writes them where it keeps
// its settings; the example only marks them saved.
func (example *example) saveShop() {
	example.shop.MarkSaved()
	example.window.Notices.Notify("Saved the shop settings")
}
