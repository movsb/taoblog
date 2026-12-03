package open_graph

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/movsb/taoblog/modules/utils"
)

func TestGen(t *testing.T) {
	t.SkipNow()
	png, err := GenerateImage(
		`陪她去流浪`,
		`以前为了学习编程语言标准库，单独建，后来发现更新得很慢`,
		`这这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容这里是一段摘要内容里是一段摘要内容`,
		bytes.NewReader(utils.Must1(os.ReadFile(`av.png`))),
		bytes.NewReader(utils.Must1(os.ReadFile(`bg.avif`))),
	)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(`output.png`, png, 0644)
}

func TestLayout(t *testing.T) {
	parsed, err := loadFont()
	if err != nil {
		t.Fatal(err)
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 40, DPI: 72})
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	for _, text := range []string{"中文没有空格也能正确换行，这是长标题。", "中文 English 123 混排", "第一行\n第二行\n第三行", "e\u0301e\u0301e\u0301", ""} {
		lines := breakString(face, text, 180, 2)
		if len(lines) > 2 {
			t.Fatalf("行数超限：%q", lines)
		}
		for _, line := range lines {
			if font.MeasureString(face, line) > fixed.I(180) {
				t.Fatalf("行宽超限：%q", line)
			}
		}
	}
	if lines := breakString(face, "第一行\n第二行\n第三行", 400, 2); len(lines) != 2 || lines[1] != "第二行…" {
		t.Fatalf("显式换行截断错误：%q", lines)
	}
	if lines := breakString(face, "中文", 100, 0); len(lines) != 0 {
		t.Fatalf("没有可用高度时仍绘制：%q", lines)
	}
}

func TestGenerateImage(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			data, err := GenerateImage("陪她去流浪", "中文标题与 Open Graph 混排", strings.Repeat("这是一段中文摘要。", 60), nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, fullWidth, fullHeight) {
				t.Fatalf("图片尺寸错误：%v", img.Bounds())
			}
		})
	}
}

func TestInvalidImage(t *testing.T) {
	if _, err := GenerateImage("站点", "标题", "摘要", strings.NewReader("invalid"), nil); err == nil {
		t.Fatal("无效头像应返回错误")
	}
}
