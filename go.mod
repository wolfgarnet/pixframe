module github.com/wolfgarnet/pixframe

go 1.26.0

// A fork of ebitenui, pinned by commit. A replace doesn't carry over to the
// modules that depend on this one: each app copies this line.
replace github.com/ebitenui/ebitenui => github.com/wolfgarnet/ebitenui v0.0.0-20261228115317-7994d547e0c9

require (
	github.com/alecthomas/chroma/v2 v2.27.0
	github.com/ebitenui/ebitenui v0.7.3
	github.com/hajimehoshi/ebiten/v2 v2.9.1
	github.com/klauspost/compress v1.21.0
	github.com/stretchr/testify v1.11.1
	golang.design/x/clipboard v0.7.0
	golang.org/x/image v0.44.0
	golang.org/x/sys v0.50.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/dlclark/regexp2/v2 v2.2.1 // indirect
	github.com/ebitengine/gomobile v0.0.0-20250923094054-ea854a63cce1 // indirect
	github.com/ebitengine/hideconsole v1.0.0 // indirect
	github.com/ebitengine/purego v0.9.0 // indirect
	github.com/frustra/bbcode v0.0.0-20201127003707-6ef347fbe1c8 // indirect
	github.com/go-text/typesetting v0.3.0 // indirect
	github.com/jezek/xgb v1.1.1 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	golang.org/x/exp v0.0.0-20250305212735-054e65f0b394 // indirect
	golang.org/x/exp/shiny v0.0.0-20250305212735-054e65f0b394 // indirect
	golang.org/x/mobile v0.0.0-20231127183840-76ac6878050a // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.40.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
