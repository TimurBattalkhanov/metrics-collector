package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

var _ RequestObserver = (*HTTPObserver)(nil)

// HTTPObserver отправляет события аудита на внешний сервис по HTTP.
type HTTPObserver struct {
	client http.Client
	url    string
}

// NewHTTPObserver создаёт получателя, который шлёт события на url.
func NewHTTPObserver(url string) *HTTPObserver {
	return &HTTPObserver{
		client: http.Client{
			Timeout: 5 * time.Second,
		},
		url: url,
	}
}

// Update отправляет событие POST-запросом в JSON; ответ не 2xx считается ошибкой.
func (h *HTTPObserver) Update(event Event) error {
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	resp, err := h.client.Post(h.url, "application/json", bytes.NewBuffer(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("http status: %v", resp.StatusCode)
	}
	return nil
}
