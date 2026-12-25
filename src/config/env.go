package config

import (
	"log"
	"os"
	"reflect"

	"github.com/joho/godotenv"
)

type EnvConfig struct {
	APP_ENV      string
	API_URL      string
	API_TOKEN    string
	CLUSTER_NAME string
	TEAM         string
	ENVIRONMENT  string
	RULES_FILE   string
}

var config *EnvConfig

func GetEnvConfig() EnvConfig {
	return *config
}

func loadEnvFile() {
	log.Println("Loading .env file.")
	err := godotenv.Load(".env")
	if err != nil {
		log.Fatalf("Error loading .env file: %v", err)
	}
}

func init() {
	config = &EnvConfig{}
	_, found := os.LookupEnv("APP_ENV")
	if !found {
		loadEnvFile()
	}
	_, found = os.LookupEnv("RULES_FILE")
	if !found {
		os.Setenv("RULES_FILE", "../charts/keepup-helm-scraper/files/rules.yaml")
	}
	refl := reflect.ValueOf(config).Elem()
	numFields := refl.NumField()
	for i := 0; i < numFields; i++ {
		envName := refl.Type().Field(i).Name
		envVal, foud := os.LookupEnv(envName)
		if !foud {
			log.Fatalf("Environment not found: %v", envName)
		}
		refl.Field(i).SetString(envVal)
	}
}
