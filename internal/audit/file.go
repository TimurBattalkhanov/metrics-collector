package audit

import (
	"context"
	"encoding/json"
	"os"
	"sync"
)

var _ RequestObserver = (*FileObserver)(nil)

// FileObserver дописывает события аудита в файл, по одному JSON на строку.
type FileObserver struct {
	mu   sync.Mutex
	file *os.File
}

// NewFileObserver открывает файл path для дозаписи и создаёт его, если файла нет.
func NewFileObserver(path string) (*FileObserver, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		return nil, err
	}
	return &FileObserver{
		file: file,
	}, nil
}

// Update записывает событие в файл. Запись локальная и быстрая, поэтому контекст не используется.
func (f *FileObserver) Update(_ context.Context, event Event) error {
	rec, err := json.Marshal(event)
	if err != nil {
		return err
	}
	rec = append(rec, '\n')

	f.mu.Lock()
	defer f.mu.Unlock()

	_, err = f.file.Write(rec)
	return err
}

// Close закрывает файл.
func (f *FileObserver) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.file.Close()
}
