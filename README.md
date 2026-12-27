# pixframe

A window framework for desktop tools in Go, built on
[ebiten](https://ebitengine.org) and a fork of ebitenui. It gives an app a
window that runs the loop, a menu bar and a status bar, modals and their
Escape, tables of typed rows, forms, charts, graphs, export, a help page, themes
and keys.

```bash
go get github.com/wolfgarnet/pixframe@<commit>
```

Read [GUIDE.md](GUIDE.md) first: how to get it (an app must copy the
ebitenui `replace` line from `go.mod`), how the window works, and each
part. [example/main.go](example/main.go) is the smallest app on it.

Needs Go 1.26, cgo, and on Linux the X11 and OpenGL headers.
