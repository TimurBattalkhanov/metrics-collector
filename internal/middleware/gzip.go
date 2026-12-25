// Package middleware содержит middleware HTTP-сервера: логирование, gzip и проверку подписи.
package middleware

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"
)

var writerPool = sync.Pool{
	New: func() any {
		return gzip.NewWriter(io.Discard)
	},
}
var readerPool = sync.Pool{
	New: func() any {
		return new(gzip.Reader)
	},
}

// bufReaderPool хранит буферы чтения для gzip.Reader. Тело запроса не умеет читать
// по одному байту, и без своего буфера gzip.Reader.Reset создавал бы новый на каждый запрос.
var bufReaderPool = sync.Pool{
	New: func() any {
		return bufio.NewReader(nil)
	},
}

// emptyGzip — пустой gzip-поток; на него сбрасывается ридер перед возвратом в пул.
// Сброс на источник без gzip-заголовка не подходит: Reset вернёт ошибку раньше,
// чем внутренний распаковщик отпустит тело прошлого запроса.
var emptyGzip = func() []byte {
	var buf bytes.Buffer
	gzip.NewWriter(&buf).Close()
	return buf.Bytes()
}()

// releaseReader отвязывает ридер от тела запроса, чтобы оно не удерживалось в памяти.
func releaseReader(reader *gzip.Reader) {
	reader.Reset(bytes.NewReader(emptyGzip))
}

// releaseWriter отвязывает writer от http.ResponseWriter запроса.
func releaseWriter(writer *gzip.Writer) {
	writer.Reset(io.Discard)
}

func putReader(reader *gzip.Reader) {
	releaseReader(reader)
	readerPool.Put(reader)
}

func putBufReader(buf *bufio.Reader) {
	buf.Reset(nil)
	bufReaderPool.Put(buf)
}

func putWriter(writer *gzip.Writer) {
	releaseWriter(writer)
	writerPool.Put(writer)
}

type compressReader struct {
	r      io.ReadCloser
	buf    *bufio.Reader
	reader *gzip.Reader
}

func newCompressReader(r io.ReadCloser) (*compressReader, error) {
	buf := bufReaderPool.Get().(*bufio.Reader)
	buf.Reset(r)
	reader := readerPool.Get().(*gzip.Reader)
	err := reader.Reset(buf)
	if err != nil {
		putReader(reader)
		putBufReader(buf)
		r.Close()
		return nil, err
	}
	return &compressReader{r: r, buf: buf, reader: reader}, nil
}

type compressWriter struct {
	w           http.ResponseWriter
	writer      *gzip.Writer
	wroteHeader bool
}

func newCompressWriter(w http.ResponseWriter) *compressWriter {
	return &compressWriter{w: w}
}

func (c *compressWriter) Header() http.Header { return c.w.Header() }

func (c *compressWriter) WriteHeader(statusCode int) {
	if c.wroteHeader {
		return
	}
	c.wroteHeader = true
	ct := c.w.Header().Get("Content-Type")
	if strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "text/html") {
		c.w.Header().Set("Content-Encoding", "gzip")
		c.w.Header().Del("Content-Length")
		c.writer = writerPool.Get().(*gzip.Writer)
		c.writer.Reset(c.w)
	}
	c.w.WriteHeader(statusCode)
}

func (c *compressWriter) Write(p []byte) (int, error) {
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	if c.writer != nil {
		return c.writer.Write(p)
	}
	return c.w.Write(p)
}

func (c *compressWriter) Close() error {
	if c.writer == nil {
		return nil
	}
	err := c.writer.Close()
	putWriter(c.writer)
	return err
}

func (c *compressReader) Read(p []byte) (int, error) { return c.reader.Read(p) }

func (c *compressReader) Close() error {
	closeErr := c.r.Close()
	if err := c.reader.Close(); err != nil {
		return err
	}
	putReader(c.reader)
	putBufReader(c.buf)
	return closeErr
}

// GzipMiddleware распаковывает gzip-тело запроса и сжимает JSON- и HTML-ответы, если клиент принимает gzip.
func GzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ow := w
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			cw := newCompressWriter(w)
			ow = cw
			defer cw.Close()
		}
		if strings.Contains(r.Header.Get("Content-Encoding"), "gzip") {
			cr, err := newCompressReader(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			r.Body = cr
			defer cr.Close()
		}
		next.ServeHTTP(ow, r)
	})
}
