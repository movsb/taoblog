package open_graph

import (
	"bytes"
	"context"
	"crypto/md5"
	"embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/avif"
	"github.com/movsb/taoblog/modules/utils"
	"github.com/movsb/taoblog/modules/utils/dir"
	"github.com/movsb/taoblog/modules/version"
	"github.com/phuslu/lru"
	"github.com/rivo/uniseg"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// 生成器当前的版本号。
//
// 修改内部算法时外部应该失效，外部缓存时同时记录版本号。
const Version = 3

const (
	padding          = 80   // 整体内边距
	fullWidth        = 1200 // Open Graph 总尺寸
	fullHeight       = 630
	avatarRadius     = 100
	lineHeight       = 1.3
	chineseFontPath  = `方正楷体简体.ttf`
	fontSizeSiteName = 80
	fontSizeTitle    = 55
	fontSizeExcerpt  = 40
)

// 根据指定的参数生成 OpenGraph 图像（PNG格式）。
//
// excerpt（摘要）会被自动裁剪以适合高度。
func GenerateImage(siteName string, title, excerpt string, avatar, background io.Reader) (_ []byte, outErr error) {
	defer utils.CatchAsError(&outErr)

	parsed, err := loadFont()
	if err != nil {
		return nil, err
	}
	faces := make([]font.Face, 0, 3)
	defer func() {
		for _, face := range faces {
			face.Close()
		}
	}()
	for _, size := range []float64{fontSizeSiteName, fontSizeTitle, fontSizeExcerpt} {
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return nil, err
		}
		faces = append(faces, face)
	}

	canvas := image.NewRGBA(image.Rect(0, 0, fullWidth, fullHeight))
	draw.Draw(canvas, canvas.Bounds(), image.Black, image.Point{}, draw.Src)
	if background != nil {
		img := utils.Must1(decodeImage(background))
		scaled := utils.ResizeRGBA(img, fullWidth, fullHeight)
		filterBackground(scaled)
		draw.Draw(canvas, canvas.Bounds(), scaled, scaled.Bounds().Min, draw.Over)
	}

	w := fullWidth - padding*2 - avatarRadius*2 - padding
	y := padding
	y += drawString(canvas, siteName, padding, y, color.White, faces[0], w, textLineHeight(faces[0]))
	y += 25
	// 为摘要保留至少一行，长标题在自己的区域内省略。
	titleHeight := fullHeight - padding - y - 35 - textLineHeight(faces[2])
	y += drawString(canvas, title, padding, y, color.Gray{Y: 240}, faces[1], w, titleHeight)
	y += 35
	drawString(canvas, excerpt, padding, y, color.Gray{Y: 240}, faces[2], fullWidth-padding*2, fullHeight-y-padding)

	if avatar != nil {
		img := utils.Must1(decodeImageWithCache(avatar))
		scaled := utils.ResizeRGBA(img, avatarRadius*2, avatarRadius*2)
		rect := image.Rect(fullWidth-padding-avatarRadius*2, padding, fullWidth-padding, padding+avatarRadius*2)
		mask := image.NewAlpha(image.Rect(0, 0, avatarRadius*2, avatarRadius*2))
		for y := range mask.Rect.Dy() {
			for x := range mask.Rect.Dx() {
				dx, dy := float64(x)+0.5-avatarRadius, float64(y)+0.5-avatarRadius
				coverage := max(0.0, min(1.0, avatarRadius+0.5-math.Hypot(dx, dy)))
				mask.SetAlpha(x, y, color.Alpha{A: uint8(255 * coverage)})
			}
		}
		draw.DrawMask(canvas, rect, scaled, scaled.Bounds().Min, mask, image.Point{}, draw.Over)
	}

	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func textLineHeight(face font.Face) int {
	m := face.Metrics()
	return int(math.Ceil(float64((m.Ascent + m.Descent).Ceil()) * lineHeight))
}

func drawString(dst *image.RGBA, s string, x, y int, ink color.Color, face font.Face, maxWidth, maxHeight int) int {
	step := textLineHeight(face)
	lines := breakString(face, s, maxWidth, maxHeight/step)
	// 使用实际字体的 ascent 定位基线，并裁剪到分配的区域。
	clip := dst.Bounds().Intersect(image.Rect(x, y, x+maxWidth, y+maxHeight))
	if clip.Empty() {
		return 0
	}
	d := font.Drawer{Dst: dst.SubImage(clip).(*image.RGBA), Src: image.NewUniform(ink), Face: face}
	for i, line := range lines {
		d.Dot = fixed.P(x, y+i*step).Add(fixed.Point26_6{Y: face.Metrics().Ascent})
		d.DrawString(line)
	}
	return len(lines) * step
}

// 按实际字宽折行，保留显式换行；字素簇保持完整，避免拆开组合字符。
func breakString(face font.Face, s string, maxWidth, maxLines int) []string {
	if s == "" || maxWidth <= 0 || maxLines <= 0 {
		return nil
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	lines := []string{}
	line := ""
	clusters := uniseg.NewGraphemes(s)
	for clusters.Next() {
		cluster := clusters.Str()
		if cluster == "\n" {
			lines = append(lines, line)
			line = ""
		} else if line != "" && font.MeasureString(face, line+cluster) > fixed.I(maxWidth) {
			// 避免常见中文闭合标点落在下一行行首。
			carry := ""
			if strings.ContainsAny(cluster, "，。！？；：、）》】」』…,.!?;:") {
				g := uniseg.NewGraphemes(line)
				last := 0
				for g.Next() {
					last, _ = g.Positions()
				}
				if last > 0 && font.MeasureString(face, line[last:]+cluster) <= fixed.I(maxWidth) {
					carry, line = line[last:], line[:last]
				}
			}
			lines = append(lines, line)
			line = carry + cluster
		} else {
			line += cluster
		}
		if len(lines) == maxLines {
			if line != "" || clusters.Next() {
				lines[maxLines-1] = ellipsize(face, lines[maxLines-1], maxWidth)
			}
			return lines
		}
	}
	return append(lines, line)
}

func ellipsize(face font.Face, s string, width int) string {
	const suffix = "…"
	if font.MeasureString(face, suffix) > fixed.I(width) {
		return ""
	}
	parts := []string{}
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		parts = append(parts, g.Str())
	}
	for len(parts) > 0 && font.MeasureString(face, strings.Join(parts, "")+suffix) > fixed.I(width) {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, "") + suffix
}

type _CheckSum [md5.Size]byte

var imageCache = lru.NewTTLCache[_CheckSum, image.Image](8)

func decodeImageWithCache(r io.Reader) (image.Image, error) {
	dup := utils.MemDupReader(r)

	md5sum := md5.New()
	io.Copy(md5sum, dup())
	sum := md5sum.Sum(nil)
	sum2 := [md5.Size]byte{}
	copy(sum2[:], sum)

	img, err, _ := imageCache.GetOrLoad(context.Background(), sum2, func(ctx context.Context, cs _CheckSum) (image.Image, time.Duration, error) {
		img, err := decodeImage(dup())
		return img, time.Hour, err
	})

	return img, err
}

func decodeImage(r io.Reader) (image.Image, error) {
	dup := utils.MemDupReader(r)
	img, err1 := utils.DecodeImage(dup())
	if err1 != nil {
		var err2 error
		img, err2 = avif.Decode(dup())
		if err2 != nil {
			return nil, errors.Join(err1, err2)
		}
	}
	return img, nil
}

// 只共享解析后的字体；opentype.Face 有可变缓冲区，每次生成单独创建。
var loadFont = sync.OnceValues(func() (*opentype.Font, error) {
	fsys := utils.IIF[fs.FS](version.DevMode(), localChineseFontDir, embedChineseFontDir)
	file, err := fsys.Open(chineseFontPath)
	if err != nil {
		return nil, fmt.Errorf("打开 Open Graph 字体：%w", err)
	}
	// os.DirFS 与 embed.FS 打开的字体均支持 ReaderAt。
	// 解析后的字体会持续引用 reader，成功后保持文件打开，按需读取字形。
	reader, ok := file.(io.ReaderAt)
	if !ok {
		file.Close()
		return nil, fmt.Errorf("Open Graph 字体文件不支持 io.ReaderAt")
	}
	parsed, err := opentype.ParseReaderAt(reader)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("解析 Open Graph 字体：%w", err)
	}
	return parsed, nil
})

//go:embed 方正楷体简体.ttf
var embedChineseFontDir embed.FS
var localChineseFontDir = os.DirFS(dir.SourceAbsoluteDir().Join())

//go:generate bash -c "! [ -r 方正楷体简体.ttf ] && curl -L -o 方正楷体简体.ttf https://github.com/movsb/taoblog/raw/refs/heads/assets/assets/%E6%96%B9%E6%AD%A3%E6%A5%B7%E4%BD%93%E7%AE%80%E4%BD%93.ttf || true"
