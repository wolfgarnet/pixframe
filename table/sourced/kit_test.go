package sourced

import (
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func testKit() widgets.Kit {
	theme := look.Dark
	return widgets.Kit{Theme: &theme, Scale: 1}
}
