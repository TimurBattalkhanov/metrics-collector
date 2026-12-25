package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

var _ RequestObserver = (*HTTPObserver)(nil)

// maxDrainBytes ограничивает, сколько байт тела ответа дочитывается перед закрытием.
const maxDrainBytes = 64 * 1024

const (
	// maxAttempts — сколько раз событие отправляется, включая первую попытку.
	maxAttempts = 3
	// defaultBackoff — пауза перед первым повтором; перед каждым следующим она удваивается.
	defaultBackoff = 100 * time.Millisecond
)

// HTTPObserver отправляет события аудита на внешний сервис по HTTP.
type HTTPObserver struct {
	client  http.Client
	url     string
	backoff time.Duration
}

// NewHTTPObserver создаёт получателя, который шлёт события на urlRaw. Невалидный адрес возвращает ошибку.
func NewHTTPObserver(urlRaw string) (*HTTPObserver, error) {
	uri, err := url.Parse(urlRaw)
	if err != nil {
		return nil, err
	}
	if uri.Scheme != "http" && uri.Scheme != "https" {
		return nil, fmt.Errorf("invalid URL scheme: %s", uri.Scheme)
	}
	if uri.Host == "" {
		return nil, fmt.Errorf("invalid URL: %s", uri)
	}
	return &HTTPObserver{
		client: http.Client{
			Timeout: 5 * time.Second,
		},
		url:     urlRaw,
		backoff: defaultBackoff,
	}, nil
}

// Update отправляет событие POST-запросом в JSON; ответ не 2xx считается ошибкой.
// Сетевые ошибки и ответы 5xx повторяются до maxAttempts раз с растущей паузой,
// ответы 4xx не повторяются. Отмена ctx прерывает и запрос, и ожидание между попытками.
func (h *HTTPObserver) Update(ctx context.Context, event Event) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}

	backoff := h.backoff
	for attempt := 1; ; attempt++ {
		retry, err := h.send(ctx, body)
		if err == nil {
			return nil
		}
		if !retry || attempt == maxAttempts {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
}

// send делает одну попытку отправки. retry сообщает, имеет ли смысл повторять после ошибки.
func (h *HTTPObserver) send(ctx context.Context, body []byte) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		// Сетевую ошибку повторяем, если только запрос не отменили через ctx.
		return ctx.Err() == nil, err
	}
	defer func() {
		// Дочитываем тело, чтобы соединение вернулось в пул keep-alive.
		io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
		resp.Body.Close()
	}()

	if resp.StatusCode >= 500 {
		return true, fmt.Errorf("http status: %v", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return false, fmt.Errorf("http status: %v", resp.StatusCode)
	}
	return false, nil
}
