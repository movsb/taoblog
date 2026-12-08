package plantuml

import (
	"bytes"
	"log"
	"regexp"

	"github.com/PuerkitoBio/goquery"
)

// 移除：<?xml...?>
// 移除 <!--SRC=...-->
// https://regex101.com/r/ouWYn8/1
var stripRe = regexp.MustCompile(`<\?(?U:.+)\?>|<!--SRC=(?U:.+)-->`)

func strip(svg []byte) []byte {
	return stripRe.ReplaceAllLiteral(svg, nil)
}

func style(svg []byte, darkMode bool) []byte {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(svg))
	if err != nil {
		log.Println(`解析 svg 出错：`, err)
		return svg
	}

	// 添加一些特定的类，用于识别
	if svg := doc.Find(`svg`); true {
		// 透明：为了使图片预览功能使用页面相同的背景色。
		// NOTE：也可以包在 div 中，然后用 :nth-child(1/2) 来选择。
		svg.AddClass(`plantuml`, `transparent`)

		if darkMode {
			svg.AddClass(`dark`)
			// 默认隐藏，防止在 RSS 不加载样式时显示两张图片。
			svg.SetAttr(`style`, svg.AttrOr(`style`, ``)+`display:none;`)
		}
	}

	buf := bytes.NewBuffer(nil)
	goquery.Render(buf, doc.Find(`body`).Children().First())
	return buf.Bytes()
}
