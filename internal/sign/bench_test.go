package sign

import (
	"bytes"
	"testing"
)

func BenchmarkCalcHash(b *testing.B) {
	key := "secret key"
	data := bytes.Repeat([]byte(`{"id":"Alloc","type":"gauge","value":1234567.5},`), 40)

	b.ReportAllocs()
	for b.Loop() {
		CalcHash(key, data)
	}
}
