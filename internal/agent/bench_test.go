package agent

import (
	"testing"

	"github.com/go-resty/resty/v2"
)

func BenchmarkBuildBatch(b *testing.B) {
	gauges := collect()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buildBatch(gauges, 5)
	}
}

func BenchmarkGzipCompressBody(b *testing.B) {
	client := resty.New()
	metrics := buildBatch(collect(), 5)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := client.R().SetBody(metrics)
		if err := gzipCompressBody(client, req); err != nil {
			b.Fatal(err)
		}
	}
}
