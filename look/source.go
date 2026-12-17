package look

// SourceOf is theme as a Source that Make lays over any base to give it
// back: each colour, the palette and the effect, written out. It carries
// a theme where only words go, as to another process. A colour that is
// nil is left out, and keeps the base's.
func SourceOf[T any, P Themed[T]](theme T) Source {
	source := Source{Colours: map[string]any{}, Palette: map[string]any{}}
	for _, name := range ColourNames[T]() {
		if colour, ok := ColourOf(theme, name); ok && colour != nil {
			source.Colours[name] = Format(colour)
		}
	}
	chrome := P(&theme).Chrome()
	for name, colour := range chrome.Palette {
		if colour != nil {
			source.Palette[name] = Format(colour)
		}
	}
	source.Effect = EffectSourceOf(chrome.Effect)
	return source
}

// EffectSourceOf is an effect as a Source writes it; for no effect, one
// that drops the base's.
func EffectSourceOf(effect Effect) *EffectSource {
	if effect.Name == "" {
		return &EffectSource{Name: NoEffect}
	}
	written := &EffectSource{Name: effect.Name, Strength: FormatPercent(effect.Strength)}
	if effect.Tint != nil {
		written.Tint = Format(effect.Tint)
	}
	return written
}
