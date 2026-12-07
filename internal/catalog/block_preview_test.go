package catalog

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestBlockPreviewUsesFaceTexturesAndModelHeight(t *testing.T) {
	faces := map[string]color.NRGBA{
		"up":    {R: 255, A: 255},
		"north": {G: 255, A: 255},
		"east":  {B: 255, A: 255},
	}
	files := paletteFiles{textures: make(map[string]*image.NRGBA)}
	element := modelElement{To: modelPoint{16, 16, 16}, Faces: make(map[string]modelFace)}
	for side, tint := range faces {
		path := "test:block/" + side
		texture := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		draw.Draw(texture, texture.Bounds(), image.NewUniform(tint), image.Point{}, draw.Src)
		files.textures[assetName(path, "textures", ".png")] = texture
		element.Faces[side] = modelFace{Texture: path}
	}
	full := files.renderBlockPreview("test:block", inventoryModel{Elements: []modelElement{element}})
	element.To[1] = 8
	slab := files.renderBlockPreview("test:slab", inventoryModel{Elements: []modelElement{element}})
	if full == nil || slab == nil {
		t.Fatal("block and slab must both produce thumbnails")
	}

	counts := [3]int{}
	bounds := func(preview *image.NRGBA) image.Rectangle {
		var opaque image.Rectangle
		for y := range preview.Bounds().Dy() {
			for x := range preview.Bounds().Dx() {
				pixel := preview.NRGBAAt(x, y)
				if pixel.A != 0 {
					opaque = opaque.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		return opaque
	}
	for y := range full.Bounds().Dy() {
		for x := range full.Bounds().Dx() {
			pixel := full.NRGBAAt(x, y)
			for channel, value := range [3]uint8{pixel.R, pixel.G, pixel.B} {
				if value != 0 && pixel.A != 0 {
					counts[channel]++
				}
			}
		}
	}
	for side, count := range counts {
		if count < 100 {
			t.Fatalf("face color %d appears in only %d pixels", side, count)
		}
	}
	slabBounds, fullBounds := bounds(slab), bounds(full)
	if slabBounds.Dx() != fullBounds.Dx() || slabBounds.Dy() >= fullBounds.Dy() {
		t.Fatalf("slab bounds %v should have the same width and lower height than the full block %v", slabBounds, fullBounds)
	}
}
