package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
)

const (
	Directory   = ".senluo"
	maxDocument = 32 * 1024 * 1024
	maxTexture  = 4 * 1024 * 1024
)

type Texture struct {
	ID      string `json:"id"`
	Preview string `json:"preview"`
}

func Load(root string) (Catalog, error) {
	file := filepath.Join(root, Directory, "catalog.json")
	data, err := readLimit(file, maxDocument)
	if errors.Is(err, os.ErrNotExist) {
		return Empty(), nil
	}
	if err != nil {
		return Catalog{}, fmt.Errorf("无法读取项目内容：%w", err)
	}
	var content Catalog
	if err := json.Unmarshal(data, &content); err != nil {
		return Catalog{}, fmt.Errorf("项目内容文件无法解析：%w", err)
	}
	return content, Validate(&content)
}

// Save is called under the project's content lock. The revision detects concurrent editor changes.
func Save(root, namespace string, current Catalog, updated Catalog) (Catalog, error) {
	if updated.Revision != current.Revision {
		return Catalog{}, errors.New("项目内容已变更，请重新加载后保存")
	}
	if err := Validate(&updated); err != nil {
		return Catalog{}, err
	}
	for _, item := range updated.Items {
		if item.Texture != "" {
			if _, err := os.Stat(texturePath(root, item.Texture)); err != nil {
				return Catalog{}, fmt.Errorf("物品 %s 的纹理文件缺失", item.Key())
			}
		}
	}
	updated.Revision++
	_, err := PrepareForge(root, namespace, updated)
	return updated, err
}

func BuildSnapshot(root string) (string, error) {
	data, err := readLimit(filepath.Join(root, Directory, "catalog.json"), maxDocument)
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, "build", "senluo-input", fmt.Sprintf("%x.json", sha256.Sum256(data)))
	return path, writeChanged(path, data)
}

func readLimit(path string, max int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	contents, err := io.ReadAll(io.LimitReader(file, max+1))
	if err == nil && int64(len(contents)) > max {
		return nil, fmt.Errorf("文件超过 %d MiB", max/(1024*1024))
	}
	return contents, err
}

func writeAtomic(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(parent, ".senluo-write-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err := errors.Join(err, temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func texturePath(root, id string) string {
	return filepath.Join(root, Directory, "textures", id+".png")
}

func ImportTexture(root, source string) (Texture, error) {
	data, err := readLimit(source, maxTexture)
	if err != nil {
		return Texture{}, err
	}
	return storeTexture(root, data)
}

func storeTexture(root string, data []byte) (Texture, error) {
	icon, err := texturePreview(data)
	if err != nil {
		return Texture{}, err
	}
	id := fmt.Sprintf("%x", sha256.Sum256(data))
	if err := writeAtomic(texturePath(root, id), data); err != nil {
		return Texture{}, err
	}
	return Texture{ID: id, Preview: icon}, nil
}

func texturePreview(data []byte) (string, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || len(data) > maxTexture || config.Width > 1024 || config.Height > 1024 {
		return "", errors.New("请选择有效的 PNG，宽高不超过 1024 像素且文件不超过 4 MiB")
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("无法解码此 PNG")
	}
	width, height := config.Width, config.Height
	if longest := max(width, height); longest > 32 {
		width, height = max(1, width*32/longest), max(1, height*32/longest)
	}
	preview := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			preview.Set(x, y, source.At(x*config.Width/width, y*config.Height/height))
		}
	}
	return pngPreview(preview)
}

func pngPreview(preview image.Image) (string, error) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, preview); err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()), nil
}

func Previews(root string, content Catalog) map[string]string {
	previews := make(map[string]string)
	for _, item := range content.Items {
		if item.Texture == "" || previews[item.Texture] != "" {
			continue
		}
		data, err := readLimit(texturePath(root, item.Texture), maxTexture)
		if err == nil {
			previews[item.Texture], _ = texturePreview(data)
		}
	}
	return previews
}
