package common

import (
	"os"
	"strconv"
	"strings"
	"time"
)

var config = map[string]string{
	"POSTGRES_USER":                   "admin",
	"POSTGRES_PASSWORD":               "personalbizfinder",
	"POSTGRES_DB":                     "bizfinder",
	"DATABASE_URL":                    "",
	"HTTP_PORT":                       "8080",
	"LOG_LEVEL":                       "debug",
	"HTTP_READ_TIMEOUT":               "5",
	"HTTP_WRITE_TIMEOUT":              "10",
	"HTTP_IDLE_TIMEOUT":               "120",
	"ENABLE_GO_PROFILING":             "false",
	"ENABLE_PROMETHEUS":               "false",
	"SWAGGER_HOST":                    "localhost:8080",
	"DB_TIMEOUT_SECONDS_POSTGRES":     "120",
	"DB_TIMEOUT_MILLIS_POSTGRES":      "2000",
	"DB_LOCK_TIMEOUT_MILLIS_POSTGRES": "120000",
	"DB_HOST_POSTGRES_WRITE":          "localhost",
	"DB_HOST_POSTGRES_READ":           "localhost",
	"DB_PORT_POSTGRES":                "5432",
	"DB_MAX_IDLE_CONNS_POSTGRES":      "10",
	"DB_MAX_OPEN_CONNS_POSTGRES":      "10",
	"DB_CONN_MAX_LIFETIME_POSTGRES":   "300",
	"ENABLE_DD_DATABASE_TRACE":        "false",
	"ELASTICSEARCH_URL":               "",
	"ELASTICSEARCH_INDEX":             "businesses",
	"REDIS_URL":                       "",
}

func init() {
	LoadEnvironment()
}

func GetEnv(key string) string {
	return config[key]
}

func GetEnvInt(key string) int {
	i := 0
	i, _ = strconv.Atoi(config[key])
	return i
}

func GetEnvFloat(key string) float64 {
	f, _ := GetFloat(GetEnv(key))
	return f
}

func GetFloat(key string) (float64, error) {
	return strconv.ParseFloat(config[key], 64)
}

func GetEnvBool(key string) bool {
	v := GetEnv(key)
	return strings.EqualFold(v, "true")
}

func GetEnvDurationMilliseconds(key string) time.Duration {
	return time.Duration(GetEnvInt(key)) * time.Millisecond
}

func GetEnvDurationSeconds(key string) time.Duration {
	return time.Duration(GetEnvInt(key)) * time.Second
}

func GetEnvDurationHours(key string) time.Duration {
	return time.Duration(GetEnvInt(key)) * time.Hour
}

func SetEnv(key string, value string) {
	config[key] = value
}

func LoadEnvironment() {
	envVarsToSet := make(map[string]struct{})

	for _, ev := range os.Environ() {
		set := strings.Split(ev, "=")
		envVarsToSet[set[0]] = struct{}{}
	}

	for k := range config {
		v := os.Getenv(k)
		if _, set := envVarsToSet[k]; set {
			config[k] = v
		}
	}
}
