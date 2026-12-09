package look

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// appTheme is an app's theme as the framework meets it: Theme embedded,
// a colour of its own, extra colours in a map, and a role that follows
// its own colour.
type appTheme struct {
	Theme
	Ink    color.Color
	Inks   map[string]color.Color
	follow *appTheme
}

func (appTheme) RoleDefaults() map[string]string { return map[string]string{"notice": "ink"} }

func (appTheme) ExtraColourNames() []string { return []string{"inks.deep", "inks.pale"} }

func (theme appTheme) ExtraColour(name string) (color.Color, bool) {
	kind, ok := strings.CutPrefix(name, "inks.")
	if !ok || (kind != "deep" && kind != "pale") {
		return nil, false
	}
	return theme.Inks[kind], true
}

func (theme *appTheme) SetExtraColour(name string, colour color.Color) bool {
	kind, ok := strings.CutPrefix(name, "inks.")
	if !ok {
		return false
	}
	theme.Inks[kind] = colour
	return true
}

func (theme *appTheme) LiveRest(from *appTheme) { theme.follow = from }

func appBase() appTheme {
	return WithRoles(appTheme{
		Theme: Dark,
		Ink:   hex(0x112233),
		Inks:  map[string]color.Color{"deep": hex(0x000011), "pale": hex(0xddddff)},
	})
}

func TestAppThemeNames(t *testing.T) {
	names := ColourNames[appTheme]()
	assert.Equal(t, "background", names[0], "the embedded colours, first")
	assert.Contains(t, names, "notice", "the roles")
	assert.Contains(t, names, "ink", "the app's own")
	assert.Equal(t, []string{"inks.deep", "inks.pale"}, names[len(names)-2:], "the extras, last")
	assert.NotContains(t, names, "theme", "not the embedded struct itself")

	base := appBase()
	colour, ok := ColourOf(base, "selection")
	assert.True(t, ok)
	assert.Equal(t, Dark.Selection, colour)
	colour, ok = ColourOf(base, "inks.pale")
	assert.True(t, ok)
	assert.Equal(t, hex(0xddddff), colour)
	_, ok = ColourOf(base, "nothing")
	assert.False(t, ok)

	assert.Equal(t, hex(0x112233), base.Notice, "a role set from what it follows")
	assert.True(t, FollowsDefault(base, "notice"))
	assert.False(t, FollowsDefault(base, "ink"), "not a role")
}

func TestAppThemeMake(t *testing.T) {
	base := appBase()
	base.Inks = map[string]color.Color{"deep": base.Inks["deep"], "pale": base.Inks["pale"]}
	made, evaluate, err := Make(base, Source{Colours: map[string]any{
		"background": "#010203",
		"ink":        "#445566",
		"inks.deep":  "mix(ink, background, 0%)",
	}})
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{1, 2, 3, 0xff}, made.Background, "an embedded colour")
	assert.Equal(t, color.NRGBA{0x44, 0x55, 0x66, 0xff}, made.Ink, "the app's own")
	assert.Equal(t, color.NRGBA{0x44, 0x55, 0x66, 0xff}, made.Inks["deep"], "an extra, from the others")
	assert.Equal(t, color.NRGBA{0x44, 0x55, 0x66, 0xff}, made.Notice, "a role follows what it follows")
	assert.Equal(t, hex(0x112233), base.Ink, "the base untouched")

	more, err := evaluate("lighten(ink, 0%)")
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0x44, 0x55, 0x66, 0xff}, more, "the evaluator knows the source's names")

	own, _, err := Make(base, Source{Colours: map[string]any{"notice": "#ff0000", "ink": "#445566"}})
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0xff, 0, 0, 0xff}, own.Notice, "a role set is kept")
	child, _, err := Make(own, Source{Colours: map[string]any{"ink": "#000000"}})
	require.NoError(t, err)
	assert.Equal(t, color.NRGBA{0xff, 0, 0, 0xff}, child.Notice, "a base's own role stays its own")

	_, _, err = Make(base, Source{Colours: map[string]any{"inc": "#000000"}})
	assert.ErrorIs(t, err, ErrNoSuchColour)
	assert.ErrorContains(t, err, "colours.inc: no such colour")
	_, _, err = Make(base, Source{Palette: map[string]any{"inks": "#000000"}})
	assert.ErrorContains(t, err, "palette.inks: a colour of the theme has that name")
}

func TestAppThemeLive(t *testing.T) {
	inUse := appBase()
	live := Live(&inUse)
	same := func(want color.Color, got color.Color) bool {
		return nrgba(want) == nrgba(got)
	}
	assert.True(t, same(inUse.Background, live.Background))
	assert.True(t, same(inUse.Ink, live.Ink))
	assert.Same(t, &inUse, live.follow, "the app's own rest")

	inUse.Background, inUse.Ink = hex(0xffffff), hex(0x00ff00)
	assert.True(t, same(hex(0xffffff), live.Background), "an embedded colour follows")
	assert.True(t, same(hex(0x00ff00), live.Ink), "the app's own follows")
	assert.Nil(t, live.Palette, "colours only")
}
