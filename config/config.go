package config

import (
	"log"
	"os"
	"time"
)

type Mode int

const (
	Test Mode = iota
	Dev
)

type Env struct {
	EnvMode           Mode
	DB_URI            string
	IP                string
	Port              string
	Secret            []byte
	AccessExpiraton   time.Duration
	RefreshExpiration time.Duration
	TLSCredsFolder    string
}

func GetConfig() *Env {
	return &Env{
		EnvMode:           loadMode("EnvMode", Dev),
		DB_URI:            loadEnvAsString("DB_URI", ""),
		IP:                loadEnvAsString("IP", "localhost"),
		Port:              loadEnvAsString("Port", "8080"),
		Secret:            []byte(loadEnvAsString("Secret", "")),
		AccessExpiraton:   loadEnvAsDuraton("AccessExpiration", 20*time.Minute),
		RefreshExpiration: loadEnvAsDuraton("RefreshExpiration", 30*24*time.Hour),
		TLSCredsFolder:    loadEnvAsString("TLSCreds", "tls"),
	}
}
func loadMode(name string, defaultValue Mode) Mode {
	value, ok := os.LookupEnv(name)
	if !ok {
		return defaultValue
	}
	switch value {
	case "dev":
		return Dev
	case "test":
		return Test
	default:
		panic("unknown EnvMode")
	}
}
func loadEnvAsDuraton(name string, defaultValue time.Duration) time.Duration {
	value, ok := os.LookupEnv(name)
	if !ok {
		return defaultValue
	}
	duration, err := time.ParseDuration(value)
	if err != nil {
		log.Fatal(err)
	}
	return duration
}
func loadEnvAsString(name string, defaultValue string) string {
	value, ok := os.LookupEnv(name)
	if !ok {
		if defaultValue == "" {
			log.Fatalf("%s not found in .env", name)
		}
		return defaultValue
	}
	return value
}
