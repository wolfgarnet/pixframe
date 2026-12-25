package main

import (
	"image/color"
	"slices"
	"time"

	"github.com/wolfgarnet/pixframe/history"
)

// shopSettings are the shop's settings, shown in a sheet made from them:
// a value changed there is written back here.
type shopSettings struct {
	Name     string        `sheet:",required" desc:"What the shop is called on its signs"`
	Staff    int           `sheet:",min=1,max=500" desc:"How many work there"`
	Discount float64       `sheet:",slider,min=0,max=50,step=0.5" desc:"Off every sale, in percent"`
	VAT      string        `sheet:",kind=decimal,min=0,max=100" desc:"The tax on a sale, in percent"`
	Delivery time.Duration `sheet:",fallback=1h" desc:"How long a delivery takes"`
	Opened   time.Time     `desc:"The day the shop first opened"`
	Code     string        `sheet:",kind=id,readonly" desc:"How the books know the shop"`
	Currency string        `sheet:",choices=DKK|EUR|SEK" desc:"What prices are in"`
	Days     []string      `sheet:",choices=Mon|Tue|Wed|Thu|Fri|Sat|Sun" desc:"The days it opens"`
	Open     bool          `desc:"Whether it is open today"`
	Sign     color.NRGBA   `desc:"The colour of the shop's signs"`
	Contact  shopContact   `desc:"How customers reach the shop"`
	Markets  []shopMarket  `sheet:",open,item=Market" desc:"Where it has a stall"`
}

// shopContact is how customers reach the shop.
type shopContact struct {
	Phone   string
	Email   string `sheet:",hint=shop@example.com"`
	Receipt string `sheet:",fallback=Thank you!" desc:"The line at a receipt's foot"`
}

// shopMarket is a market the shop has stalls at.
type shopMarket struct {
	Name   string `sheet:",required" desc:"What the market is called"`
	City   string
	Stalls int `sheet:",min=0,max=20,hint=1" desc:"How many stalls the shop has there"`
}

// newShop is the shop as it starts.
func newShop() shopSettings {
	return shopSettings{Name: "Fruit & Co", Staff: 4, Discount: 2.5, Opened: time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC),
		Code: "fc-1", Currency: "EUR", Days: []string{"Mon", "Tue", "Wed", "Thu", "Fri"}, Open: true,
		Sign: color.NRGBA{0xc0, 0x39, 0x2b, 0xff}, Contact: shopContact{Phone: "+45 12 34 56 78"},
		Markets: []shopMarket{{Name: "North", City: "Aarhus", Stalls: 2}, {Name: "Harbour", City: "Aalborg", Stalls: 1}}}
}

// countryVAT is the VAT the shop's country sets, which the shop's own
// stands over.
const countryVAT = "25"

// saveShop saves the shop's settings: an app writes them where it keeps
// its settings; the example only marks them saved.
func (example *example) saveShop() {
	example.shop.MarkSaved()
	example.shopHistory.MarkSaved()
	example.window.Notices.Notify("Saved the shop settings")
}

// clone is the settings with slices of their own, so a later change
// doesn't reach into it.
func (settings shopSettings) clone() shopSettings {
	settings.Days = slices.Clone(settings.Days)
	settings.Markets = slices.Clone(settings.Markets)
	return settings
}

// shopChanged keeps a change to the shop's settings as a step to undo:
// the settings whole, before and after.
func (example *example) shopChanged(path string) {
	before, after := example.shopKept, example.shopSettings.clone()
	example.shopKept = after
	example.shopHistory.Add(history.Step{
		Name: "Change " + path,
		Join: path,
		Undo: func() { example.putShop(before, path) },
		Redo: func() { example.putShop(after, path) },
	})
}

// putShop puts the shop's settings as they were, and shows where they
// changed.
func (example *example) putShop(settings shopSettings, path string) {
	example.shopSettings, example.shopKept = settings.clone(), settings
	if err := example.shop.Reload(); err != nil {
		example.window.Notices.Notify("Not shown: " + err.Error())
		return
	}
	example.shop.Mark(path)
	example.put("shop")
}

// typing says whether a text field has the keys: the window's answer,
// but for the shop's sheet only while a field of it is open.
func (example *example) typing() bool {
	if example.shop.Focused() && example.window.TopOverlay() == nil {
		return example.shop.Typing()
	}
	return example.window.TakesKeys()
}
