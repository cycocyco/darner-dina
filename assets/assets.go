// Package assets embeds files that ship inside the executable.
//
// The bundled Inter faces are licensed under the SIL Open Font License 1.1.
package assets

import _ "embed"

//go:embed icon.png
var iconPNG []byte

//go:embed fonts/Inter-Regular.otf
var interRegular []byte

//go:embed fonts/Inter-Medium.otf
var interMedium []byte

//go:embed fonts/Inter-SemiBold.otf
var interSemiBold []byte

//go:embed fonts/Inter-Bold.otf
var interBold []byte

// Font is a font file and the family name it is registered under.
type Font struct {
	Family string
	Data   []byte
}

// Fonts returns the bundled font faces.
func Fonts() []Font {
	return []Font{
		{Family: "Inter", Data: interRegular},
		{Family: "Inter", Data: interMedium},
		{Family: "Inter", Data: interSemiBold},
		{Family: "Inter", Data: interBold},
	}
}

// IconPNG returns the selected black-and-white line-dragonfly app icon
// (assets/icon.png, 256×256).
func IconPNG() []byte { return iconPNG }
