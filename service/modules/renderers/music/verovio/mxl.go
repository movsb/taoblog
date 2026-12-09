package verovio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"strings"
)

const maxXMLBytes = 1 << 20
const maxMXLBytes = 4 << 20

func readLimited(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("乐谱文件超出大小限制")
	}
	return data, nil
}

// Read the declared MusicXML root document without extracting archive paths.
func readMXL(reader io.Reader) ([]byte, error) {
	data, err := readLimited(reader, maxMXLBytes)
	if err != nil {
		return nil, err
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("无效的 MXL 压缩文件：%w", err)
	}
	if len(archive.File) > 1024 {
		return nil, fmt.Errorf("MXL 文件条目过多")
	}
	files := map[string]*zip.File{}
	for _, file := range archive.File {
		if _, exists := files[file.Name]; exists {
			return nil, fmt.Errorf("MXL 包含重复文件：%s", file.Name)
		}
		files[file.Name] = file
	}
	read := func(name string, limit int64) ([]byte, error) {
		if !fs.ValidPath(name) || strings.Contains(name, "\\") {
			return nil, fmt.Errorf("无效的 MXL 内部路径")
		}
		file := files[name]
		if file == nil || file.FileInfo().IsDir() {
			return nil, fmt.Errorf("MXL 缺少文件：%s", name)
		}
		if file.UncompressedSize64 > uint64(limit) {
			return nil, fmt.Errorf("MXL 内部文件过大：%s", name)
		}
		stream, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer stream.Close()
		return readLimited(stream, limit)
	}
	container, err := read("META-INF/container.xml", 64<<10)
	if err != nil {
		return nil, err
	}
	var manifest struct {
		XMLName   xml.Name `xml:"container"`
		Rootfiles []struct {
			Path      string `xml:"full-path,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if err := xml.Unmarshal(container, &manifest); err != nil {
		return nil, fmt.Errorf("无效的 MXL 目录：%w", err)
	}
	for _, root := range manifest.Rootfiles {
		if root.MediaType == "application/vnd.recordare.musicxml+xml" || root.MediaType == "" {
			return read(root.Path, maxXMLBytes)
		}
	}
	return nil, fmt.Errorf("MXL 未声明 MusicXML 乐谱")
}
