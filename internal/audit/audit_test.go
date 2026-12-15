package audit

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type fakeObserver struct {
	events []Event
	err    error
}

func (f *fakeObserver) Update(event Event) error {
	f.events = append(f.events, event)
	return f.err
}

func TestRequestAudit_NotifyAllObservers(t *testing.T) {
	first := &fakeObserver{}
	second := &fakeObserver{}
	event := Event{Timestamp: 12345678, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}

	auditor := &RequestAudit{}
	auditor.Register(first)
	auditor.Register(second)
	auditor.Notify(event)

	assert.Equal(t, []Event{event}, first.events)
	assert.Equal(t, []Event{event}, second.events)
}

func TestRequestAudit_ObserverErrorDoesNotStopOthers(t *testing.T) {
	failing := &fakeObserver{err: errors.New("receiver is down")}
	healthy := &fakeObserver{}
	event := Event{Timestamp: 1, Metrics: []string{"PollCount"}, IPAddress: "10.0.0.1"}

	auditor := &RequestAudit{}
	auditor.Register(failing)
	auditor.Register(healthy)
	auditor.Notify(event)

	assert.Equal(t, []Event{event}, failing.events)
	assert.Equal(t, []Event{event}, healthy.events)
}

func TestRequestAudit_NotifyWithoutObservers(t *testing.T) {
	auditor := &RequestAudit{}

	assert.NotPanics(t, func() {
		auditor.Notify(Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"})
	})
}

func TestRequestAudit_EveryNotifyIsDelivered(t *testing.T) {
	observer := &fakeObserver{}
	first := Event{Timestamp: 1, Metrics: []string{"Alloc"}, IPAddress: "10.0.0.1"}
	second := Event{Timestamp: 2, Metrics: []string{"Frees"}, IPAddress: "10.0.0.2"}

	auditor := &RequestAudit{}
	auditor.Register(observer)
	auditor.Notify(first)
	auditor.Notify(second)

	assert.Equal(t, []Event{first, second}, observer.events)
}
