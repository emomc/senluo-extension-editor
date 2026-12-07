package catalog

import (
	"archive/zip"
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"io"
	"maps"
	"strings"
)

const paletteTextureLimit = 1 << 20

type inventoryModel struct {
	Textures map[string]string
	Elements []modelElement
	GUI      *modelGUI
}

type modelFile struct {
	Parent   string            `json:"parent"`
	Loader   string            `json:"loader"`
	Textures map[string]string `json:"textures"`
	Elements []modelElement    `json:"elements"`
	Display  struct {
		GUI *modelGUI `json:"gui"`
	} `json:"display"`
	Overrides []struct {
		Model string `json:"model"`
	} `json:"overrides"`
	Base         *modelFile `json:"base"`
	Perspectives struct {
		GUI *modelFile `json:"gui"`
	} `json:"perspectives"`
}

type modelPoint [3]float64

type modelGUI struct {
	Rotation *modelPoint `json:"rotation"`
	Scale    *modelPoint `json:"scale"`
}

type modelElement struct {
	From     modelPoint            `json:"from"`
	To       modelPoint            `json:"to"`
	Rotation *modelElementRotation `json:"rotation"`
	Shade    *bool                 `json:"shade"`
	Faces    map[string]modelFace  `json:"faces"`
}

type modelElementRotation struct {
	Origin  modelPoint `json:"origin"`
	Axis    string     `json:"axis"`
	Angle   float64    `json:"angle"`
	Rescale bool       `json:"rescale"`
}

type modelFace struct {
	Texture   string      `json:"texture"`
	UV        *[4]float64 `json:"uv"`
	Rotation  int         `json:"rotation"`
	TintIndex *int        `json:"tintindex"`
}

func (files *paletteFiles) itemModel(ref string) inventoryModel {
	resolved := inventoryModel{Textures: make(map[string]string)}
	files.readModel(ref, &resolved, 12)
	return resolved
}

func (files *paletteFiles) readModel(ref string, dst *inventoryModel, remaining int) {
	if ref == "" || remaining == 0 {
		return
	}
	var model modelFile
	if decodeArchive(files.find(assetName(ref, "models", ".json")), 256<<10, &model) {
		files.mergeModel(&model, dst, remaining)
	}
}

func (files *paletteFiles) mergeModel(model *modelFile, dst *inventoryModel, remaining int) {
	if model == nil || remaining == 0 {
		return
	}
	if model.Loader == "forge:separate_transforms" {
		view := model.Perspectives.GUI
		if view == nil {
			view = model.Base
		}
		files.mergeModel(view, dst, remaining-1)
	} else {
		files.readModel(model.Parent, dst, remaining-1)
	}
	if model.Display.GUI != nil {
		dst.GUI = model.Display.GUI
	}
	if model.Elements != nil {
		dst.Elements = model.Elements
	}
	maps.Copy(dst.Textures, model.Textures)
	if len(dst.Textures) == 0 && len(dst.Elements) == 0 && len(model.Overrides) != 0 {
		files.readModel(model.Overrides[0].Model, dst, remaining-1)
	}
}

func resolveModelTexture(ref string, textures map[string]string) string {
	for depth := 0; depth < 12 && strings.HasPrefix(ref, "#"); depth++ {
		ref = textures[ref[1:]]
	}
	return ref
}

func (files *paletteFiles) textureData(ref string) []byte {
	return readPalettePNG(files.find(assetName(ref, "textures", ".png")))
}

func readPalettePNG(file *zip.File) []byte {
	if file == nil || file.UncompressedSize64 > paletteTextureLimit {
		return nil
	}
	reader, err := file.Open()
	if err != nil {
		return nil
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, paletteTextureLimit))
	if err != nil {
		return nil
	}
	return data
}

func (files *paletteFiles) modelTexture(ref string) *image.NRGBA {
	name := assetName(ref, "textures", ".png")
	if name == "" {
		return nil
	}
	if texture, found := files.textures[name]; found {
		return texture
	}
	texture := files.loadModelTexture(name)
	files.textures[name] = texture
	return texture
}

func (files *paletteFiles) loadModelTexture(name string) *image.NRGBA {
	data := readPalettePNG(files.find(name))
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width > 1024 || config.Height > 1024 {
		return nil
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	width, height := config.Width, config.Height
	var meta struct {
		Animation *struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"animation"`
	}
	if decodeArchive(files.find(name+".mcmeta"), 64<<10, &meta) && meta.Animation != nil {
		frameWidth, frameHeight := meta.Animation.Width, meta.Animation.Height
		if frameWidth == 0 && frameHeight == 0 {
			frameWidth, frameHeight = min(width, height), min(width, height)
		}
		if frameWidth > 0 && frameWidth <= width {
			width = frameWidth
		}
		if frameHeight > 0 && frameHeight <= height {
			height = frameHeight
		}
	}
	texture := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.Draw(texture, texture.Bounds(), source, source.Bounds().Min, draw.Src)
	return texture
}
