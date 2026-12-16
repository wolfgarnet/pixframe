package main

import (
	"image/color"
	"time"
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
	example.window.Notices.Notify("Saved the shop settings")
}
