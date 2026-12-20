package storage

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const fileCacheMaxSize int64 = 1 << 30
const fileCacheMaxAge = 24 * time.Hour

type FileCache struct {
	root    *os.Root
	lock    sync.Mutex
	maxSize int64
	cancel  context.CancelFunc
	done    chan struct{}
}

func NewFileCache(root *os.Root) *FileCache {
	ctx, cancel := context.WithCancel(context.Background())
	fc := &FileCache{root: root, maxSize: fileCacheMaxSize, cancel: cancel, done: make(chan struct{})}
	// 启动时按磁盘上的访问时间清理，不重置已有缓存的过期时间。
	fc.lock.Lock()
	if err := fc.prune(0); err != nil {
		log.Println(err)
	}
	fc.lock.Unlock()
	go fc.clean(ctx)
	return fc
}

func (fc *FileCache) Close() {
	fc.cancel()
	<-fc.done
}

func (fc *FileCache) pathOf(pid int, digest string) string {
	return fmt.Sprintf(`%s%08x%02x`, digest, pid, 1)
}

func (fc *FileCache) DeletePost(pid int) error {
	fc.lock.Lock()
	defer fc.lock.Unlock()
	entries, err := fs.ReadDir(fc.root.FS(), ".")
	if err != nil {
		return err
	}
	suffix := fmt.Sprintf("%08x%02x", pid, 1)
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".cache-") || !strings.HasSuffix(entry.Name(), suffix) {
			continue
		}
		if err := fc.root.Remove(entry.Name()); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (fc *FileCache) Open(pid int, digest string, size int64) (fs.File, error) {
	fc.lock.Lock()
	defer fc.lock.Unlock()
	name := fc.pathOf(pid, digest)
	file, err := fc.root.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != size || time.Since(info.ModTime()) >= fileCacheMaxAge {
		file.Close()
		if info.Mode().IsRegular() {
			_ = fc.root.Remove(name)
		}
		return nil, os.ErrNotExist
	}
	// 修改时间只用于缓存淘汰，附件自身的时间仍取数据库元数据。
	now := time.Now()
	if err := fc.root.Chtimes(name, now, now); err != nil {
		log.Println(err)
	}
	return file, nil
}

func (fc *FileCache) Create(pid int, digest string, data []byte) error {
	fc.lock.Lock()
	defer fc.lock.Unlock()
	size := int64(len(data))
	if size > fc.maxSize {
		return nil
	}
	name := fc.pathOf(pid, digest)
	// 已打开的文件描述符仍可正常读取；新读取只能看到完整的新文件。
	if err := fc.root.Remove(name); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := fc.prune(size); err != nil {
		return err
	}
	tmp := ".cache-" + rand.Text()
	fp, err := fc.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer fc.root.Remove(tmp)
	n, writeErr := fp.Write(data)
	closeErr := fp.Close()
	if writeErr != nil {
		return writeErr
	}
	if n != len(data) {
		return io.ErrShortWrite
	}
	if closeErr != nil {
		return closeErr
	}
	return fc.root.Rename(tmp, name)
}

// 调用时持锁；为即将写入的数据预留空间。
func (fc *FileCache) prune(reserve int64) error {
	entries, err := fs.ReadDir(fc.root.FS(), ".")
	if err != nil {
		return err
	}
	type cachedFile struct {
		name     string
		size     int64
		accessed time.Time
	}
	var files []cachedFile
	var total int64
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".cache-") || time.Since(info.ModTime()) >= fileCacheMaxAge {
			if err := fc.root.Remove(entry.Name()); err != nil {
				return err
			}
			continue
		}
		files = append(files, cachedFile{entry.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].accessed.Before(files[j].accessed) })
	for _, file := range files {
		if total+reserve <= fc.maxSize {
			break
		}
		if err := fc.root.Remove(file.name); err != nil {
			return err
		}
		total -= file.size
	}
	return nil
}

func (fc *FileCache) clean(ctx context.Context) {
	defer close(fc.done)
	ticker := time.NewTicker(time.Minute * 10)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fc.lock.Lock()
			if err := fc.prune(0); err != nil {
				log.Println(err)
			}
			fc.lock.Unlock()
		}
	}
}
