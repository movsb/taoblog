package verovio

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv"
	"github.com/movsb/taoblog/service/modules/renderers/music/verovio/internal/vrv/base"
)

// The Emscripten host exposes only the WASM's own embedded font files. It never
// opens host files, starts processes, or provides network access.
type host struct {
	module *base.Module
	files  map[string][]byte
	fds    map[int32]*file
	nextFD int32
	logs   strings.Builder
}
type file struct {
	name      string
	data      []byte
	offset    int64
	directory bool
}

func (h *host) memory() []byte       { return vrv.Memory(h.module) }
func (h *host) u32(ptr int32) uint32 { return binary.LittleEndian.Uint32(h.memory()[uint32(ptr):]) }
func (h *host) put32(ptr int32, value uint32) {
	binary.LittleEndian.PutUint32(h.memory()[uint32(ptr):], value)
}
func (h *host) text(ptr int32) string {
	data := h.memory()[uint32(ptr):]
	end := bytes.IndexByte(data, 0)
	if end < 0 {
		panic("unterminated WASM string")
	}
	return string(data[:end])
}
func (h *host) cstring(value string) int32 {
	ptr := vrv.Malloc(h.module, int32(len(value)+1))
	if ptr == 0 {
		panic("Verovio memory exhausted")
	}
	copy(h.memory()[uint32(ptr):], value)
	h.memory()[uint32(ptr)+uint32(len(value))] = 0
	return ptr
}
func (h *host) Emscripten_fs_load_embedded_files(_ *base.Module, ptr int32) {
	for h.u32(ptr) != 0 {
		name, size, data := h.text(int32(h.u32(ptr))), h.u32(ptr+4), h.u32(ptr+8)
		h.files[path.Clean("/"+name)] = h.memory()[data : data+size]
		ptr += 12
	}
}
func (h *host) Syscall_openat(_ *base.Module, dirfd, ptr, flags, args int32) int32 {
	name := h.text(ptr)
	if !strings.HasPrefix(name, "/") {
		parent := "/"
		if dirfd != -100 {
			f := h.fds[dirfd]
			if f == nil {
				return -8
			}
			parent = f.name
		}
		name = path.Join(parent, name)
	}
	name = path.Clean(name)
	// O_WRONLY / O_RDWR / O_CREAT / O_TRUNC are never needed for rendering.
	if flags&(3|64|512) != 0 {
		return -2
	}
	data, exists := h.files[name]
	directory := name == "/"
	if !exists {
		for file := range h.files {
			if strings.HasPrefix(file, strings.TrimSuffix(name, "/")+"/") {
				directory = true
				break
			}
		}
		if !directory {
			return -44
		}
	}
	h.nextFD++
	h.fds[h.nextFD] = &file{name: name, data: data, directory: directory}
	return h.nextFD
}
func (h *host) Syscall_fcntl64(_ *base.Module, fd, command, args int32) int32 {
	if h.fds[fd] == nil {
		return -8
	}
	switch command {
	case 1, 2, 3, 4:
		return 0
	default:
		return -28
	}
}
func (h *host) Syscall_ioctl(_ *base.Module, fd, request, args int32) int32 { return -59 }
func (h *host) Syscall_getdents64(_ *base.Module, fd, ptr, size int32) int32 {
	f := h.fds[fd]
	if f == nil {
		return -8
	}
	if !f.directory {
		return -54
	}
	children := map[string]bool{".": true, "..": true}
	prefix := strings.TrimSuffix(f.name, "/") + "/"
	for name := range h.files {
		if tail, ok := strings.CutPrefix(name, prefix); ok {
			child, _, directory := strings.Cut(tail, "/")
			children[child] = directory
		}
	}
	names := make([]string, 0, len(children))
	for name := range children {
		names = append(names, name)
	}
	sort.Strings(names)
	written := int32(0)
	for f.offset < int64(len(names)) {
		name := names[f.offset]
		length := int32((19 + len(name) + 1 + 7) &^ 7)
		if written+length > size {
			break
		}
		entry := h.memory()[uint32(ptr+written):uint32(ptr+written+length)]
		clear(entry)
		binary.LittleEndian.PutUint64(entry, uint64(f.offset+1))
		binary.LittleEndian.PutUint64(entry[8:], uint64(f.offset+1))
		binary.LittleEndian.PutUint16(entry[16:], uint16(length))
		entry[18] = 8
		if children[name] {
			entry[18] = 4
		}
		copy(entry[19:], name)
		written += length
		f.offset++
	}
	return written
}
func (h *host) Fd_close(_ *base.Module, fd int32) int32 {
	if h.fds[fd] == nil {
		return 8
	}
	delete(h.fds, fd)
	return 0
}
func (h *host) Fd_read(_ *base.Module, fd, vectors, count, result int32) int32 {
	f := h.fds[fd]
	if f == nil || f.directory {
		return 8
	}
	var read uint32
	if f.offset >= int64(len(f.data)) {
		h.put32(result, 0)
		return 0
	}
	for i := int32(0); i < count; i++ {
		ptr, size := h.u32(vectors+i*8), h.u32(vectors+i*8+4)
		n := copy(h.memory()[ptr:ptr+size], f.data[f.offset:])
		f.offset += int64(n)
		read += uint32(n)
		if uint32(n) < size {
			break
		}
	}
	h.put32(result, read)
	return 0
}
func (h *host) Fd_seek(_ *base.Module, fd int32, offset int64, whence, result int32) int32 {
	f := h.fds[fd]
	if f == nil {
		return 8
	}
	switch whence {
	case 1:
		offset += f.offset
	case 2:
		offset += int64(len(f.data))
	case 0:
	default:
		return 28
	}
	if offset < 0 {
		return 28
	}
	f.offset = offset
	binary.LittleEndian.PutUint64(h.memory()[uint32(result):], uint64(offset))
	return 0
}
func (h *host) Fd_write(_ *base.Module, fd, vectors, count, result int32) int32 {
	if fd != 1 && fd != 2 {
		return 8
	}
	var written uint32
	for i := int32(0); i < count; i++ {
		ptr, size := h.u32(vectors+i*8), h.u32(vectors+i*8+4)
		if h.logs.Len() < 16384 {
			h.logs.Write(h.memory()[ptr : ptr+size])
		}
		written += size
	}
	h.put32(result, written)
	return 0
}
func (h *host) Environ_get(_ *base.Module, environment, buffer int32) int32 { return 0 }
func (h *host) Environ_sizes_get(_ *base.Module, count, size int32) int32 {
	h.put32(count, 0)
	h.put32(size, 0)
	return 0
}
func (h *host) Random_get(_ *base.Module, ptr, size int32) int32 {
	if _, err := io.ReadFull(rand.Reader, h.memory()[uint32(ptr):uint32(ptr)+uint32(size)]); err != nil {
		return 29
	}
	return 0
}
func (h *host) Emscripten_date_now(_ *base.Module) float64 { return float64(time.Now().UnixMilli()) }
func (h *host) Emscripten_resize_heap(_ *base.Module, size int32) int32 {
	requested := uint64(uint32(size))
	if requested > 256<<20 {
		return 0
	}
	current := uint64(len(h.memory()))
	if requested <= current {
		return 1
	}
	if vrv.GrowMemory(h.module, int32((requested-current+65535)/65536)) < 0 {
		return 0
	}
	return 1
}
func (h *host) Emscripten_asm_const_int(_ *base.Module, code, signature, args int32) int32 {
	// The pinned module uses these five console functions only for logging.
	if code < 3167056 || code > 3167202 {
		panic(fmt.Sprintf("unsupported Verovio ASM constant: %d", code))
	}
	message := h.text(int32(h.u32(args)))
	if h.logs.Len() < 16384 {
		h.logs.WriteString(message)
		h.logs.WriteByte('\n')
	}
	return 0
}
func (h *host) Assert_fail(_ *base.Module, condition, source, line, function int32) {
	panic(fmt.Sprintf("Verovio assertion: %s (%s:%d)", h.text(condition), h.text(source), line))
}
func (h *host) Abort_js(_ *base.Module)         { panic("Verovio aborted") }
func (h *host) Exit(_ *base.Module, code int32) { panic(fmt.Sprintf("Verovio exited: %d", code)) }
func (h *host) Localtime_js(_ *base.Module, seconds int64, ptr int32) int32 {
	t := time.Unix(seconds, 0).UTC()
	values := []int{t.Second(), t.Minute(), t.Hour(), t.Day(), int(t.Month()) - 1, t.Year() - 1900, int(t.Weekday()), t.YearDay() - 1, 0, 0, 0}
	for i, v := range values {
		h.put32(ptr+int32(i*4), uint32(v))
	}
	return 0
}
func (h *host) Mktime_js(_ *base.Module, ptr int32) int64 {
	t := time.Date(int(h.u32(ptr+20))+1900, time.Month(h.u32(ptr+16)+1), int(h.u32(ptr+12)), int(h.u32(ptr+8)), int(h.u32(ptr+4)), int(h.u32(ptr)), 0, time.UTC)
	h.Localtime_js(h.module, t.Unix(), ptr)
	return t.Unix()
}
func (h *host) Tzset_js(_ *base.Module, timezone, daylight, standard, summer int32) {
	h.put32(timezone, 0)
	h.put32(daylight, 0)
	copy(h.memory()[uint32(standard):], "UTC\x00")
	copy(h.memory()[uint32(summer):], "UTC\x00")
}
