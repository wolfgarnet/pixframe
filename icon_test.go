package pixframe

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIconSizes(t *testing.T) {
	red := color.RGBA{R: 200, A: 255}
	tests := []struct {
		name string
		size int
		want []int
	}{
		{"a large icon gets every size, and itself", 512, []int{16, 24, 32, 48, 64, 128, 256, 512}},
		{"one of the sizes is itself, not made again", 256, []int{16, 24, 32, 48, 64, 128, 256}},
		{"a small one is never scaled up", 40, []int{16, 24, 32, 40}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			icon := image.NewRGBA(image.Rect(0, 0, test.size, test.size))
			for y := range test.size {
				for x := range test.size {
					icon.Set(x, y, red)
				}
			}
			sizes := IconSizes(icon)
			require.Len(t, sizes, len(test.want))
			for index, want := range test.want {
				assert.Equal(t, want, sizes[index].Bounds().Dx())
				assert.Equal(t, want, sizes[index].Bounds().Dy())
			}
			assert.Same(t, icon, sizes[len(sizes)-1], "the icon as given, last")
			r, _, _, a := sizes[0].At(8, 8).RGBA()
			assert.Equal(t, uint32(0xffff), a, "scaled, it keeps its colour")
			assert.InDelta(t, 200*0x101, r, 0x200)
		})
	}
	assert.Nil(t, IconSizes(nil))
}

func TestIconIsKept(t *testing.T) {
	icon := image.NewRGBA(image.Rect(0, 0, 32, 32))
	SetIcon(icon)
	assert.Same(t, icon, Icon())
}
