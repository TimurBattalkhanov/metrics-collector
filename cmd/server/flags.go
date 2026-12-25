package main

import (
	"flag"
	"log"
	"os"
	"strconv"
)

// ServerConfig содержит настройки сервера.
type ServerConfig struct {
	Address         string
	StoreInterval   int
	FileStoragePath string
	Restore         bool
	DatabaseDSN     string
	Key             string
	AuditFile       string
	AuditURL        string
	PprofAddress    string
}

// NewServerConfig читает настройки из флагов и переменных окружения; переменные окружения важнее флагов.
func NewServerConfig() ServerConfig {
	var cfg ServerConfig
	flag.StringVar(&cfg.Address, "a", "localhost:8080", "address and port to run server")
	flag.IntVar(&cfg.StoreInterval, "i", 300, "store interval in seconds")
	flag.StringVar(&cfg.FileStoragePath, "f", "/tmp/metrics-store.json", "file storage path")
	flag.BoolVar(&cfg.Restore, "r", false, "restore files")
	flag.StringVar(&cfg.DatabaseDSN, "d", "", "database DSN") // value example postgres://user:password@localhost:5432/postgres
	flag.StringVar(&cfg.Key, "k", "", "secret key")
	flag.StringVar(&cfg.AuditFile, "audit-file", "", "audit file path")
	flag.StringVar(&cfg.AuditURL, "audit-url", "", "audit url")
	flag.StringVar(&cfg.PprofAddress, "pprof-address", "", "address and port of pprof server, empty disables profiling")
	flag.Parse()

	if address, ok := os.LookupEnv("ADDRESS"); ok {
		cfg.Address = address
	}

	if path, ok := os.LookupEnv("FILE_STORAGE_PATH"); ok {
		cfg.FileStoragePath = path
	}

	if storeIntervalRaw, ok := os.LookupEnv("STORE_INTERVAL"); ok {
		interval, err := strconv.Atoi(storeIntervalRaw)
		if err != nil {
			log.Fatalf("invalid STORE_INTERVAL: %v", err)
		}
		cfg.StoreInterval = interval
	}

	if restoreRaw, ok := os.LookupEnv("RESTORE"); ok {
		restore, err := strconv.ParseBool(restoreRaw)
		if err != nil {
			log.Fatalf("invalid RESTORE: %v", err)
		}
		cfg.Restore = restore
	}

	if cfg.StoreInterval < 0 {
		log.Fatalf("store interval must be greater than or equal to 0, provided %d", cfg.StoreInterval)
	}

	if dbDSN, ok := os.LookupEnv("DATABASE_DSN"); ok {
		cfg.DatabaseDSN = dbDSN
	}

	if key, ok := os.LookupEnv("KEY"); ok {
		cfg.Key = key
	}

	if auditFile, ok := os.LookupEnv("AUDIT_FILE"); ok {
		cfg.AuditFile = auditFile
	}

	if auditURL, ok := os.LookupEnv("AUDIT_URL"); ok {
		cfg.AuditURL = auditURL
	}

	if pprofAddress, ok := os.LookupEnv("PPROF_ADDRESS"); ok {
		cfg.PprofAddress = pprofAddress
	}

	return cfg
}
