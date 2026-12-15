package audit

import (
	"encoding/json"
	"os"
	"sync"
)

var _ RequestObserver = (*FileObserver)(nil)

type FileObserver struct {
	mu   sync.Mutex
	file *os.File
}

func NewFileObserver(path string) (*FileObserver, error) {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0666)
	if err != nil {
		return nil, err
	}
	return &FileObserver{
		file: file,
	}, nil
}

func (f *FileObserver) Update(event Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	rec, err := json.Marshal(event)
	if err != nil {
		return err
	}
	rec = append(rec, '\n')
	_, err = f.file.Write(rec)
	return err
}

func (f *FileObserver) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.file.Close()
}
