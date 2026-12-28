package look

import "image/color"

// hex is a colour written as 0xrrggbb, wholly opaque.
func hex(value uint32) color.NRGBA {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), 0xff}
}

// Dark is light text on a dark window, for an app with no theme of its
// own.
var Dark = Theme{
	Background:          hex(0x0d1117),
	HeaderBackground:    hex(0x161b22),
	Text:                hex(0xe6edf3),
	Dim:                 hex(0x7d8590),
	Accent:              hex(0x2f81f7),
	Tag:                 hex(0xd29922),
	Selection:           color.NRGBA{0x38, 0x8b, 0xfd, 0x66},
	Match:               color.NRGBA{0xbb, 0x80, 0x09, 0x66},
	ScrollTrack:         hex(0x10151c),
	ScrollThumb:         color.NRGBA{0x8b, 0x94, 0x9e, 0x40},
	Button:              hex(0x30363d),
	ButtonHover:         hex(0x3d444d),
	ButtonPressed:       hex(0x48505a),
	ButtonOn:            hex(0x48505a),
	ButtonOnHover:       hex(0x525a64),
	ButtonOnPressed:     hex(0x5a626c),
	Picked:              hex(0x2f5a8f),
	PickedHover:         hex(0x38669e),
	PickedPressed:       hex(0x4272ad),
	Overlay:             color.NRGBA{0, 0, 0, 0x99},
	Creature:            hex(0xe3b341),
	Shade:               color.NRGBA{0, 0, 0, 0x66},
	Raised:              hex(0x1d232b),
	ListMark:            hex(0x7d8590),
	ListSelected:        hex(0x1f3a5f),
	ListFocused:         hex(0x21262d),
	ScrollHandle:        hex(0x48505a),
	ScrollHandleHover:   hex(0x606872),
	ScrollHandlePressed: hex(0x707882),
	CheckMark:           hex(0xffffff),
	Strong:              hex(0xffffff),
	Notice:              hex(0xe3b341),
	Problem:             hex(0xf85149),
	Link:                hex(0x58a6ff),
	Highlight:           hex(0xe3b341),
	MatchText:           hex(0x58a6ff),
	Border:              hex(0x30363d),
	TooltipBackground:   hex(0x131a24),
}

// Light is dark text on a white window, for an app with no theme of
// its own.
var Light = Theme{
	Background:          hex(0xffffff),
	HeaderBackground:    hex(0xf6f8fa),
	Text:                hex(0x1f2328),
	Dim:                 hex(0x656d76),
	Accent:              hex(0x0969da),
	Tag:                 hex(0x9a6700),
	Selection:           color.NRGBA{0x09, 0x69, 0xda, 0x33},
	Match:               color.NRGBA{0xd4, 0xa7, 0x2c, 0x66},
	ScrollTrack:         hex(0xf0f2f4),
	ScrollThumb:         color.NRGBA{0x65, 0x6d, 0x76, 0x55},
	Button:              hex(0xeaeef2),
	ButtonHover:         hex(0xdde3e9),
	ButtonPressed:       hex(0xd0d7de),
	ButtonOn:            hex(0xd0d7de),
	ButtonOnHover:       hex(0xc4cdd5),
	ButtonOnPressed:     hex(0xb9c3cc),
	Picked:              hex(0xb6d7ff),
	PickedHover:         hex(0xa5cdff),
	PickedPressed:       hex(0x94c3ff),
	Overlay:             color.NRGBA{0x1f, 0x23, 0x28, 0x66},
	Creature:            hex(0x9a6700),
	Shade:               color.NRGBA{0x1f, 0x23, 0x28, 0x40},
	Raised:              hex(0xeef1f4),
	ListMark:            hex(0x656d76),
	ListSelected:        hex(0xddf4ff),
	ListFocused:         hex(0xeaeef2),
	ScrollHandle:        hex(0xc4cdd5),
	ScrollHandleHover:   hex(0xafb8c1),
	ScrollHandlePressed: hex(0x8c959f),
	CheckMark:           hex(0xffffff),
	Strong:              hex(0x000000),
	Notice:              hex(0xbf8700),
	Problem:             hex(0xcf222e),
	Link:                hex(0x0969da),
	Highlight:           hex(0xbf8700),
	MatchText:           hex(0x0969da),
	Border:              hex(0xd0d7de),
	TooltipBackground:   hex(0xf0f3f6),
}
