package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/menu"
)

// exampleImage is a shop's image of three layers: a base, the shop's
// app, and a fix that changes its settings and deletes what it left
// behind. The example writes it itself, so no engine is needed.
var exampleImage = imagetest.Image{
	Name: "fruit-shop:1.0",
	Layers: []imagetest.Layer{
		{CreatedBy: "/bin/sh -c #(nop) ADD file:base in /", Compression: imagetest.Gzip, Files: []imagetest.File{
			{Path: "bin", Folder: true},
			{Path: "bin/sh", Content: "#!shell", Mode: 0o755},
			{Path: "etc", Folder: true},
			{Path: "etc/hosts", Content: "127.0.0.1 localhost\n"},
			{Path: "etc/os-release", Content: "NAME=Example\n"},
			{Path: "tmp", Folder: true, Mode: 0o777},
		}},
		{CreatedBy: "/bin/sh -c #(nop) COPY dir:shop in /shop", Compression: imagetest.Zstd, Files: []imagetest.File{
			{Path: "shop", Folder: true},
			{Path: "shop/server", Content: "a server, made up", Mode: 0o755, User: "shop", Group: "shop", UID: 1000, GID: 1000},
			{Path: "shop/fruit.csv", Content: "name,price\napple,2.50\npear,3.10\nplum,4.00\n", User: "shop", Group: "shop", UID: 1000, GID: 1000},
			{Path: "shop/settings.toml", Content: "port = 8080\n", User: "shop", Group: "shop", UID: 1000, GID: 1000},
			{Path: "tmp/build.log", Content: "built\n"},
			{Path: "usr/local/bin/shop", Symlink: "/shop/server"},
		}},
		{CreatedBy: "/bin/sh -c sed -i s/8080/80/ /shop/settings.toml && rm /tmp/build.log", Files: []imagetest.File{
			{Path: "shop/settings.toml", Content: "port = 80\n", User: "shop", Group: "shop", UID: 1000, GID: 1000},
			{Path: "tmp/build.log", Whiteout: true},
		}},
	},
	Env:          []string{"PATH=/usr/local/bin:/bin", "SHOP_MODE=sell"},
	Entrypoint:   []string{"shop"},
	Cmd:          []string{"--fruit", "/shop/fruit.csv"},
	WorkingDir:   "/shop",
	User:         "shop",
	ExposedPorts: []string{"80/tcp"},
	Labels:       map[string]string{"org.opencontainers.image.title": "Fruit shop"},
	Steps:        []string{"ENV SHOP_MODE=sell", "EXPOSE 80"},
}

// writeExampleImage writes the example's image as docker save would, to
// the temporary folder, and gives its path.
func writeExampleImage() (string, error) {
	path := filepath.Join(os.TempDir(), "pixframe-example-image.tar")
	if err := imagetest.WriteDocker(path, false, exampleImage); err != nil {
		return "", fmt.Errorf("writing the example's image: %w", err)
	}
	return path, nil
}

// browseImage writes the example's image and opens it in the browser, in
// the table's place.
func (example *example) browseImage() {
	path, err := writeExampleImage()
	if err != nil {
		example.window.Notices.Notify(err.Error())
		return
	}
	example.put("image")
	example.images.Open(path)
}

// imageItems are the browser's actions as menu items.
func imageItems(actions []pixframe.Action) []menu.Item {
	var items []menu.Item
	for _, action := range actions {
		items = append(items, menu.Action(action))
	}
	return items
}
