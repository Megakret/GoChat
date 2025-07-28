package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Env struct {
	DB_URI string
	IP     string
	Port   string
	Secret []byte
}

func LoadConfig() *Env {
	godotenv.Load()
	return &Env{
		DB_URI: loadEnvAsString("DB_URI", ""),
		IP:     loadEnvAsString("IP", "localhost"),
		Port:   loadEnvAsString("Port", "8080"),
		Secret: []byte(loadEnvAsString("Secret", "")),
	}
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
