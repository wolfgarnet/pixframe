package sheet

import (
	"image/color"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

type stall struct {
	City   string
	Stalls uint8 `sheet:",min=1,max=9"`
}

type contact struct {
	Phone string
	Email string `sheet:"E-mail,hint=a@b.c"`
}

type settings struct {
	Name     string        `sheet:",required" desc:"What it is called"`
	Staff    int           `sheet:",min=1,max=500"`
	Discount float64       `sheet:",slider,min=0,max=50,step=0.5"`
	VATRate  string        `sheet:",kind=decimal"`
	Opened   time.Time     `sheet:"Opened on"`
	Wait     time.Duration `sheet:",fallback=30s"`
	Sign     color.Color
	Ink      color.NRGBA
	Currency string   `sheet:",choices=DKK|EUR"`
	Days     []string `sheet:",choices=Mon|Tue|Wed"`
	Open     bool
	Contact  contact `sheet:",open"`
	Markets  []stall `sheet:",item=Market"`
	Secret   string  `sheet:"-"`
	hidden   string
}

func sample() settings {
	return settings{Name: "Fruit", Staff: 4, Discount: 2.5, VATRate: "25", Opened: time.Date(2020, 3, 1, 0, 0, 0, 0, time.UTC),
		Sign: color.NRGBA{0xc0, 0x39, 0x2b, 0xff}, Ink: color.NRGBA{0, 0, 0, 0xff}, Currency: "EUR", Days: []string{"Mon"}, Open: true,
		Contact: contact{Phone: "555"}, Markets: []stall{{City: "Aarhus", Stalls: 2}}, hidden: "x"}
}

func structSheet(t *testing.T, value any) *Sheet {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	sheet, err := From(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, value)
	require.NoError(t, err)
	return sheet
}

func TestFromReadsAStruct(t *testing.T) {
	value := sample()
	sheet := structSheet(t, &value)
	rows := sheet.Rows()
	kinds := map[string]Kind{}
	labels := map[string]string{}
	for _, row := range rows {
		kinds[row.Name], labels[row.Name] = row.Kind, row.Label
	}
	assert.Equal(t, map[string]Kind{"Name": Text, "Staff": Integer, "Discount": Slider, "VATRate": Decimal,
		"Opened": Date, "Wait": Duration, "Sign": Colour, "Ink": Colour, "Currency": Choice, "Days": Checklist,
		"Open": Toggle, "Contact": Group, "Markets": List}, kinds, "unexported and - fields left out")
	assert.Equal(t, "VAT rate", labels["VATRate"])
	assert.Equal(t, "Opened on", labels["Opened"])
	assert.Equal(t, "What it is called", rows[0].Description)
	assert.True(t, rows[0].Required)

	values := sheet.Values()
	assert.Equal(t, form.Values{"Name": "Fruit", "Staff": "4", "Discount": "2.5", "VATRate": "25", "Opened": "2020-03-01",
		"Wait": "", "Sign": "#c0392b", "Ink": "#000000", "Currency": "EUR", "Days": "Mon", "Open": Yes,
		"Contact.Phone": "555", "Contact.Email": "", "Markets": "1", "Markets.0.City": "Aarhus", "Markets.0.Stalls": "2"}, values)
	assert.True(t, sheet.IsOpen("Contact"), "open by tag")
	assert.Equal(t, "E-mail", sheet.lookup("Contact.Email").Label)
	assert.Equal(t, "Market · Aarhus", sheet.lookup("Markets.0").label())
}

func TestFromWritesBack(t *testing.T) {
	value := sample()
	sheet := structSheet(t, &value)
	commit := func(path string, typed string) {
		t.Helper()
		sheet.Mark(path)
		sheet.Activate()
		require.Equal(t, path, sheet.Editing())
		sheet.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
		typeIn(sheet, typed)
		sheet.Key(ebiten.KeyEnter, none)
		require.Empty(t, sheet.Problem(path))
	}
	commit("Staff", "12")
	commit("Opened", "2021-06-30")
	commit("Wait", "1m")
	commit("Contact.Email", "a@b.c")
	commit("Markets.0.Stalls", "3")
	sheet.Mark("Open")
	sheet.Activate()
	sheet.Set("Name", "Not written") // Set is the app's own change
	assert.Equal(t, 12, value.Staff)
	assert.Equal(t, time.Date(2021, 6, 30, 0, 0, 0, 0, time.UTC), value.Opened)
	assert.Equal(t, time.Minute, value.Wait)
	assert.Equal(t, "a@b.c", value.Contact.Email)
	assert.Equal(t, uint8(3), value.Markets[0].Stalls)
	assert.False(t, value.Open)
	assert.Equal(t, "Fruit", value.Name)

	sheet.Mark("Markets.0.Stalls")
	sheet.Activate()
	typeIn(sheet, "300")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "From 1 to 9", sheet.Problem("Markets.0.Stalls"))
	sheet.Escape()

	sheet.Add("Markets")
	require.Len(t, value.Markets, 2, "an item added is appended")
	sheet.Mark("Markets.1.City")
	sheet.Activate()
	typeIn(sheet, "Odense")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "Odense", value.Markets[1].City)
	sheet.Remove("Markets.0")
	assert.Equal(t, []stall{{City: "Odense"}}, value.Markets, "an item removed is taken out")
}

func TestFromTooLarge(t *testing.T) {
	var value struct{ Small int8 }
	sheet := structSheet(t, &value)
	sheet.Activate()
	typeIn(sheet, "300")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "Too large or small for it", sheet.Problem("Small"))
	assert.Zero(t, value.Small)
}

func TestReload(t *testing.T) {
	value := sample()
	sheet := structSheet(t, &value)
	sheet.SetOpen("Markets", true)
	sheet.Mark("Staff")
	value.Staff = 9
	value.Markets = append(value.Markets, stall{City: "Vejle"})
	require.NoError(t, sheet.Reload())
	staff, _ := sheet.Value("Staff")
	assert.Equal(t, "9", staff)
	assert.Equal(t, []string{"Staff", "Markets", "Markets.1.City", "Markets.1.Stalls"}, sheet.Modified(),
		"judged against what was saved; rows that weren't there are new")
	assert.True(t, sheet.IsOpen("Markets"), "folds kept")
	assert.Equal(t, "Staff", sheet.Marked())
}

func TestFromRefuses(t *testing.T) {
	cases := map[string]any{
		"not a pointer": settings{},
		"a map":         &struct{ Prices map[string]int }{},
		"a pointer":     &struct{ Next *int }{},
		"bare strings":  &struct{ Tags []string }{},
		"an unknown kind": &struct {
			Name string `sheet:",kind=money"`
		}{},
		"a bad bound": &struct {
			Count int `sheet:",min=few"`
		}{},
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := From(widgets.Kit{}, value)
			assert.Error(t, err)
		})
	}
	_, err := From(widgets.Kit{}, &struct{ Prices map[string]int }{})
	assert.ErrorContains(t, err, "field Prices")
}

func TestLabelOf(t *testing.T) {
	for name, label := range map[string]string{"OpensAt": "Opens at", "VAT": "VAT", "VATRate": "VAT rate",
		"Name": "Name", "URLPath": "URL path", "Stalls2": "Stalls2"} {
		assert.Equal(t, label, labelOf(name), name)
	}
}
