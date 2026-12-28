package camera

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Faces are a text face at each zoom: its own size scaled, so text stays
// sharp, where it is a face whose size can be changed.
type Faces struct {
	face   *text.Face
	scaled map[float64]text.Face
}

// NewFaces scales a face, which may change under it as the kit's does.
func NewFaces(face *text.Face) Faces {
	return Faces{face: face, scaled: map[float64]text.Face{}}
}

// At is the face at a zoom.
func (faces *Faces) At(zoom float64) text.Face {
	if zoom == 1 {
		return *faces.face
	}
	if face, ok := faces.scaled[zoom]; ok {
		return face
	}
	scaled := *faces.face
	if goFace, ok := scaled.(*text.GoTextFace); ok {
		copied := *goFace
		copied.Size *= zoom
		scaled = &copied
	}
	if len(faces.scaled) > 32 {
		clear(faces.scaled) // zoomed through many sizes: start again
	}
	faces.scaled[zoom] = scaled
	return scaled
}

// LineHeight is the height of a line of a face.
func LineHeight(face text.Face) float64 {
	metrics := face.Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent + metrics.HLineGap)
}
