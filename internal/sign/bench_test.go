package sign

import (
	"bytes"
	"testing"
)

func BenchmarkCalcHash(b *testing.B) {
	key := "secret key"
	data := bytes.Repeat([]byte(`{"id":"Alloc","type":"gauge","value":1234567.5},`), 40)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CalcHash(key, data)
	}
}
