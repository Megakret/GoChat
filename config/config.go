package config

import (
	"fmt"
	"os"
	"time"
)

type Mode int

const (
	Dev Mode = iota
	Production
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
	ShutdownTimeout   time.Duration
	LogFile           string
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
		ShutdownTimeout:   loadEnvAsDuraton("ShutdownTimeout", 5*time.Second),
		LogFile:           loadEnvAsString("LogFile", "server.log"),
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
	case "production":
		return Production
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
		panic(err)
	}
	return duration
}
func loadEnvAsString(name string, defaultValue string) string {
	value, ok := os.LookupEnv(name)
	if !ok {
		if defaultValue == "" {
			panic(fmt.Sprintf("%s not found in .env", name))
		}
		return defaultValue
	}
	return value
}
