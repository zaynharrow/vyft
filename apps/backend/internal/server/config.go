package server

import (
	"os"
	"time"
)

type Config struct {
	Addr              string
	ShutdownTimeout   time.Duration
	BasicAuthUser     string
	BasicAuthPass     string
	KubeconfigPath    string
	OperatorNamespace string
}

func LoadConfig() Config {
	return Config{
		Addr:              env("ADDR", ":8080"),
		ShutdownTimeout:   10 * time.Second,
		BasicAuthUser:     env("BASIC_AUTH_USER", "admin"),
		BasicAuthPass:     env("BASIC_AUTH_PASS", "admin"),
		KubeconfigPath:    os.Getenv("KUBECONFIG"),
		OperatorNamespace: env("OPERATOR_NAMESPACE", "vyft"),
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
