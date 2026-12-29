// Package assets embeds files that ship inside the executable.
//
// The bundled MiSans faces are used under the MiSans Font Intellectual
// Property License Agreement (see fonts/MiSans-LICENSE.pdf); the interface
// notes the use of MiSans on the About page.
package assets

import _ "embed"

//go:embed icon.png
var iconPNG []byte

//go:embed album-title.png
var albumTitlePNG []byte

//go:embed album-glow.png
var albumGlowPNG []byte

//go:embed album-divider.png
var albumDividerPNG []byte

//go:embed fonts/MiSans-Regular.ttf
var miSansRegular []byte

//go:embed fonts/MiSans-Medium.ttf
var miSansMedium []byte

// Font is a font file and the family name it is registered under.
type Font struct {
	Family string
	Data   []byte
}

// Fonts returns the bundled font faces.
func Fonts() []Font {
	// Only Regular and Medium ship; heavier weights requested by the UI
	// (Semibold/Bold) resolve to Medium, the heaviest bundled face.
	return []Font{
		{Family: "MiSans", Data: miSansRegular},
		{Family: "MiSans", Data: miSansMedium},
	}
}

// IconPNG returns the solid black dragonfly app icon on a light-gray
// rounded square (assets/icon.png, 256×256). The exe/taskbar icon comes
// from rsrc_windows_amd64.syso, regenerated from assets/icon.ico.
func IconPNG() []byte { return iconPNG }

// AlbumTitlePNG returns the album page header, "All your memories" rendered
// in the Great Vibes script face (SIL OFL 1.1, see album-title-LICENSE.txt)
// as light text on transparency.
func AlbumTitlePNG() []byte { return albumTitlePNG }

// AlbumGlowPNG returns the album page's sunset glow: a gray-pink radial
// wash on transparency, brightest at the top center, fading downward.
func AlbumGlowPNG() []byte { return albumGlowPNG }

// AlbumDividerPNG returns the album group-title divider: a short 1px
// gray-pink line on transparency, solid at the left and fading out to
// the right so it never ends in a hard cut. Shown at a fixed length.
func AlbumDividerPNG() []byte { return albumDividerPNG }
