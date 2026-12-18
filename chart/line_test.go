package chart

import (
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLinesLeaveNoHoles counts, as ebiten's stencil does, the triangles
// over each pixel of a wiggly line's stroke: each way they face is
// counted in 4 bits, so more than 15 one way leaves a hole.
func TestLinesLeaveNoHoles(t *testing.T) {
	const width, height = 700, 200
	var run []linePoint
	for index := range 400 {
		x := float64(index) * width / 400
		run = append(run, linePoint{index: index, x: x, y: 100 + 60*math.Sin(float64(index)*1.7)*math.Sin(float64(index)/23)})
	}
	for _, smooth := range []bool{false, true} {
		var line, stroke vector.Path
		linePath(&line, run, smooth)
		stroke.AddStroke(&line, &vector.AddStrokeOptions{StrokeOptions: vector.StrokeOptions{
			Width: lineWidth, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound,
		}})
		vertices, indices := stroke.AppendVerticesAndIndicesForFilling(nil, nil)
		require.Less(t, len(vertices), 1<<16, "indices are 16 bits")
		front := make([]int, width*height)
		back := make([]int, width*height)
		for at := 0; at < len(indices); at += 3 {
			a, b, c := vertices[indices[at]], vertices[indices[at+1]], vertices[indices[at+2]]
			corners := [3][2]float64{{float64(a.DstX), float64(a.DstY)}, {float64(b.DstX), float64(b.DstY)}, {float64(c.DstX), float64(c.DstY)}}
			area := (corners[1][0]-corners[0][0])*(corners[2][1]-corners[0][1]) - (corners[1][1]-corners[0][1])*(corners[2][0]-corners[0][0])
			counts := front
			if area < 0 {
				counts = back
			}
			for row := 0; row < height; row++ {
				y := float64(row) + 0.5
				left, right := math.Inf(1), math.Inf(-1)
				for edge := range 3 {
					from, to := corners[edge], corners[(edge+1)%3]
					if (from[1] <= y) == (to[1] <= y) {
						continue
					}
					x := from[0] + (y-from[1])/(to[1]-from[1])*(to[0]-from[0])
					left, right = math.Min(left, x), math.Max(right, x)
				}
				for column := max(0, int(math.Ceil(left-0.5))); column < width && float64(column)+0.5 < right; column++ {
					counts[row*width+column]++
				}
			}
		}
		assert.LessOrEqual(t, maxOf(front), 15, "smooth %v: triangles facing one way over a pixel", smooth)
		assert.LessOrEqual(t, maxOf(back), 15, "smooth %v: facing the other way", smooth)
	}
}

func maxOf(values []int) int {
	most := 0
	for _, value := range values {
		most = max(most, value)
	}
	return most
}
