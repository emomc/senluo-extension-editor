package catalog

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
)

const (
	modelX = iota
	modelY
	modelZ
)

const blockPreviewSize = 48

type textureAxis struct {
	axis    int
	reverse bool
}

type blockDirection struct {
	name  string
	axis  int
	upper bool
	u, v  textureAxis
}

// U and V also give the winding of each face, starting at its top-left corner.
var blockDirections = [...]blockDirection{
	{"down", modelY, false, textureAxis{modelX, false}, textureAxis{modelZ, true}},
	{"up", modelY, true, textureAxis{modelX, false}, textureAxis{modelZ, false}},
	{"north", modelZ, false, textureAxis{modelX, true}, textureAxis{modelY, true}},
	{"south", modelZ, true, textureAxis{modelX, false}, textureAxis{modelY, true}},
	{"west", modelX, false, textureAxis{modelZ, false}, textureAxis{modelY, true}},
	{"east", modelX, true, textureAxis{modelZ, true}, textureAxis{modelY, true}},
}

func (axis textureAxis) span(element modelElement) (start, end, uvStart, uvEnd float64) {
	lo, hi := min(element.From[axis.axis], element.To[axis.axis]), max(element.From[axis.axis], element.To[axis.axis])
	if axis.reverse {
		return hi, lo, 16 - hi, 16 - lo
	}
	return lo, hi, lo, hi
}

func (direction blockDirection) corners(element modelElement) ([3]modelPoint, [4]float64) {
	var topLeft modelPoint
	topLeft[direction.axis] = min(element.From[direction.axis], element.To[direction.axis])
	if direction.upper {
		topLeft[direction.axis] = max(element.From[direction.axis], element.To[direction.axis])
	}
	x0, x1, u0, u1 := direction.u.span(element)
	y0, y1, v0, v1 := direction.v.span(element)
	topLeft[direction.u.axis], topLeft[direction.v.axis] = x0, y0
	bottomLeft, topRight := topLeft, topLeft
	bottomLeft[direction.v.axis] = y1
	topRight[direction.u.axis] = x1
	return [3]modelPoint{topLeft, bottomLeft, topRight}, [4]float64{u0, v0, u1, v1}
}

type previewRotation struct {
	axis     int
	sin, cos float64
}

func previewRotationFor(axis int, degrees float64) previewRotation {
	sin, cos := math.Sincos(degrees * math.Pi / 180)
	return previewRotation{axis: axis, sin: sin, cos: cos}
}

func (r previewRotation) rotate(point modelPoint) modelPoint {
	first, second := (r.axis+1)%3, (r.axis+2)%3
	a, b := point[first], point[second]
	point[first] = a*r.cos - b*r.sin
	point[second] = a*r.sin + b*r.cos
	return point
}

func rotateElement(points *[3]modelPoint, source *modelElementRotation) {
	if source == nil || source.Angle == 0 {
		return
	}
	axis := strings.Index("xyz", source.Axis)
	if len(source.Axis) != 1 || axis < 0 {
		return
	}
	rotation := previewRotationFor(axis, source.Angle)
	stretch := 1.0
	if source.Rescale && math.Abs(rotation.cos) >= 0.1 {
		stretch = 1 / math.Abs(rotation.cos)
	}
	for index, point := range points {
		point = rotation.rotate(subtractPoint(point, source.Origin))
		for coord := range point {
			if coord != axis {
				point[coord] *= stretch
			}
			point[coord] += source.Origin[coord]
		}
		points[index] = point
	}
}

func modelProjection(gui *modelGUI) func(modelPoint) modelPoint {
	angles := modelPoint{30, 225, 0}
	scale := modelPoint{1, 1, 1}
	if gui != nil {
		if gui.Rotation != nil {
			angles = *gui.Rotation
		}
		if gui.Scale != nil {
			for axis, value := range *gui.Scale {
				scale[axis] = value / 0.625
			}
		}
	}
	roll := previewRotationFor(modelZ, angles[modelZ])
	yaw := previewRotationFor(modelY, angles[modelY])
	pitch := previewRotationFor(modelX, angles[modelX])
	return func(point modelPoint) modelPoint {
		for axis := range point {
			point[axis] *= scale[axis]
		}
		point = pitch.rotate(yaw.rotate(roll.rotate(point)))
		point[modelY] = -point[modelY]
		return point
	}
}

func subtractPoint(a, b modelPoint) modelPoint {
	return modelPoint{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func modelFaceShade(points [3]modelPoint, shade *bool) float64 {
	if shade != nil && !*shade {
		return 1
	}
	a, b := subtractPoint(points[1], points[0]), subtractPoint(points[2], points[0])
	x := a[1]*b[2] - a[2]*b[1]
	y := a[2]*b[0] - a[0]*b[2]
	z := a[0]*b[1] - a[1]*b[0]
	vertical := 1.0
	if y < 0 {
		vertical = 0.60
	}
	if length := x*x + y*y + z*z; length > 0 {
		return (0.68*x*x + vertical*y*y + 0.86*z*z) / length
	}
	return 1
}

func (files *paletteFiles) modelTint(id string, tintIndex *int, shade float64) modelPoint {
	tint := modelPoint{shade, shade, shade}
	if tintIndex == nil || *tintIndex < 0 || !strings.HasPrefix(id, "minecraft:") {
		return tint
	}
	var green color.NRGBA
	switch {
	case id == "minecraft:spruce_leaves":
		green = color.NRGBA{R: 97, G: 153, B: 97}
	case id == "minecraft:birch_leaves":
		green = color.NRGBA{R: 128, G: 167, B: 85}
	case id == "minecraft:grass_block":
		green = files.colormapColor("grass", color.NRGBA{R: 127, G: 178, B: 56})
	case strings.HasSuffix(id, "_leaves") || id == "minecraft:vine":
		green = files.colormapColor("foliage", color.NRGBA{R: 72, G: 181, B: 24})
	default:
		return tint
	}
	return modelPoint{shade * float64(green.R) / 255, shade * float64(green.G) / 255, shade * float64(green.B) / 255}
}

func (files *paletteFiles) colormapColor(path string, fallback color.NRGBA) color.NRGBA {
	if texture := files.modelTexture("minecraft:colormap/" + path); texture != nil {
		return texture.NRGBAAt(texture.Bounds().Dx()/2, texture.Bounds().Dy()/2)
	}
	return fallback
}

type blockQuad struct {
	points  [3]modelPoint
	uv      [3][2]float64
	texture *image.NRGBA
	tint    modelPoint
}

func (quad blockQuad) bounds() (minX, minY, maxX, maxY float64) {
	a, b, c := quad.points[0], quad.points[1], quad.points[2]
	x, y := b[0]+c[0]-a[0], b[1]+c[1]-a[1]
	return min(a[0], b[0], c[0], x), min(a[1], b[1], c[1], y), max(a[0], b[0], c[0], x), max(a[1], b[1], c[1], y)
}

func (quad blockQuad) depth() float64 { return (quad.points[1][2] + quad.points[2][2]) / 2 }

func blockFaceUV(rect [4]float64, rotation int, texture *image.NRGBA) [3][2]float64 {
	corners := [4][2]float64{{rect[0], rect[1]}, {rect[0], rect[3]}, {rect[2], rect[3]}, {rect[2], rect[1]}}
	turns := ((rotation/90)%4 + 4) % 4
	var points [3][2]float64
	for index, corner := range [3]int{0, 1, 3} {
		uv := corners[(corner+turns)%4]
		points[index] = [2]float64{uv[0] * float64(texture.Bounds().Dx()) / 16, uv[1] * float64(texture.Bounds().Dy()) / 16}
	}
	return points
}

func (files *paletteFiles) renderBlockPreview(id string, model inventoryModel) *image.NRGBA {
	if len(model.Elements) > 512 {
		return nil
	}
	project := modelProjection(model.GUI)
	quads := make([]blockQuad, 0, len(model.Elements)*3)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, element := range model.Elements {
		for _, direction := range blockDirections {
			face, ok := element.Faces[direction.name]
			if !ok {
				continue
			}
			points, uv := direction.corners(element)
			rotateElement(&points, element.Rotation)
			shade := modelFaceShade(points, element.Shade)
			for i := range points {
				points[i] = project(points[i])
			}
			horizontal := subtractPoint(points[2], points[0])
			vertical := subtractPoint(points[1], points[0])
			if horizontal[0]*vertical[1]-horizontal[1]*vertical[0] <= 1e-7 {
				continue
			}
			texture := files.modelTexture(resolveModelTexture(face.Texture, model.Textures))
			if texture == nil {
				continue
			}
			if face.UV != nil {
				uv = *face.UV
			}
			quad := blockQuad{points: points, uv: blockFaceUV(uv, face.Rotation, texture), texture: texture,
				tint: files.modelTint(id, face.TintIndex, shade)}
			x0, y0, x1, y1 := quad.bounds()
			minX, minY, maxX, maxY = min(minX, x0), min(minY, y0), max(maxX, x1), max(maxY, y1)
			quads = append(quads, quad)
		}
	}
	if len(quads) == 0 {
		return nil
	}
	// A full 16-unit cube sets the common scale. Shorter shapes keep their proportions.
	cubeExtent := 16 * (math.Sqrt2 + math.Sqrt(3)) / 2
	zoom := float64(blockPreviewSize-4) / max(cubeExtent, maxX-minX, maxY-minY)
	centerX, centerY := (minX+maxX)/2, (minY+maxY)/2
	slices.SortStableFunc(quads, func(a, b blockQuad) int { return cmp.Compare(a.depth(), b.depth()) })
	preview := image.NewNRGBA(image.Rect(0, 0, blockPreviewSize, blockPreviewSize))
	var depth [blockPreviewSize * blockPreviewSize]float64
	for i := range depth {
		depth[i] = math.Inf(-1)
	}
	drawn := false
	for _, quad := range quads {
		for i, point := range quad.points {
			quad.points[i][0] = (point[0]-centerX)*zoom + blockPreviewSize/2
			quad.points[i][1] = (point[1]-centerY)*zoom + blockPreviewSize/2
		}
		if quad.draw(preview, &depth) {
			drawn = true
		}
	}
	if !drawn {
		return nil
	}
	return preview
}

func (quad blockQuad) draw(dst *image.NRGBA, depth *[blockPreviewSize * blockPreviewSize]float64) bool {
	origin := quad.points[0]
	horizontal := subtractPoint(quad.points[2], origin)
	vertical := subtractPoint(quad.points[1], origin)
	determinant := horizontal[0]*vertical[1] - horizontal[1]*vertical[0]
	x0, y0, x1, y1 := quad.bounds()
	left, top := max(0, int(math.Floor(x0))), max(0, int(math.Floor(y0)))
	right, bottom := min(blockPreviewSize, int(math.Ceil(x1))), min(blockPreviewSize, int(math.Ceil(y1)))
	uv := quad.uv[0]
	du0, du1 := quad.uv[2][0]-uv[0], quad.uv[2][1]-uv[1]
	dv0, dv1 := quad.uv[1][0]-uv[0], quad.uv[1][1]-uv[1]
	lastX, lastY := quad.texture.Bounds().Dx()-1, quad.texture.Bounds().Dy()-1
	drawn := false
	for y := top; y < bottom; y++ {
		oy := float64(y) + 0.5 - origin[1]
		for x := left; x < right; x++ {
			ox := float64(x) + 0.5 - origin[0]
			u := (ox*vertical[1] - oy*vertical[0]) / determinant
			v := (horizontal[0]*oy - horizontal[1]*ox) / determinant
			if u < 0 || u > 1 || v < 0 || v > 1 {
				continue
			}
			index := y*blockPreviewSize + x
			z := origin[2] + u*horizontal[2] + v*vertical[2]
			if z+1e-6 < depth[index] {
				continue
			}
			sx := min(lastX, max(0, int(uv[0]+u*du0+v*dv0)))
			sy := min(lastY, max(0, int(uv[1]+u*du1+v*dv1)))
			pixel := quad.texture.NRGBAAt(sx, sy)
			if pixel.A == 0 {
				continue
			}
			pixel.R = uint8(float64(pixel.R)*quad.tint[0] + 0.5)
			pixel.G = uint8(float64(pixel.G)*quad.tint[1] + 0.5)
			pixel.B = uint8(float64(pixel.B)*quad.tint[2] + 0.5)
			if pixel.A != 255 {
				pixel = previewOver(pixel, dst.NRGBAAt(x, y))
			}
			dst.SetNRGBA(x, y, pixel)
			depth[index] = max(depth[index], z)
			drawn = true
		}
	}
	return drawn
}

func previewOver(front, back color.NRGBA) color.NRGBA {
	inFront := int(front.A) * 255
	behind := int(back.A) * (255 - int(front.A))
	total := inFront + behind
	return color.NRGBA{
		R: uint8((int(front.R)*inFront + int(back.R)*behind) / total),
		G: uint8((int(front.G)*inFront + int(back.G)*behind) / total),
		B: uint8((int(front.B)*inFront + int(back.B)*behind) / total),
		A: uint8((total + 127) / 255),
	}
}
