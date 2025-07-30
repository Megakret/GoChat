package config

import (
	"log"
	"os"
	"time"
)

type Env struct {
	DB_URI            string
	IP                string
	Port              string
	Secret            []byte
	AccessExpiraton   time.Duration
	RefreshExpiration time.Duration
}

func GetConfig() *Env {
	return &Env{
		DB_URI:            loadEnvAsString("DB_URI", ""),
		IP:                loadEnvAsString("IP", "localhost"),
		Port:              loadEnvAsString("Port", "8080"),
		Secret:            []byte(loadEnvAsString("Secret", "")),
		AccessExpiraton:   loadEnvAsDuraton("AccessExpiration", 20*time.Minute),
		RefreshExpiration: loadEnvAsDuraton("RefreshExpiration", 30*24*time.Hour),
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
