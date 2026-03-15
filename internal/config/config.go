package config

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
)

type Config struct {
	SessionStorage RedisConfig      `yaml:"session_storage" env-prefix:"SESSION_STORAGE_"`
	UserStorage    DatabaseConfig   `yaml:"user_storage"    env-prefix:"USER_STORAGE_"`
	PostStorage    DatabaseConfig   `yaml:"post_storage"    env-prefix:"POST_STORAGE_"`
	HTTPServer     HTTPServerConfig `yaml:"http_server"     env-prefix:"HTTP_SERVER_"`
	JWTSecret      string           `yaml:"jwt_secret"      env:"JWT_SECRET"      env-default:"change-me-in-production"`
}

type RedisConfig struct {
	Schema   string `yaml:"schema"   env:"SCHEMA"   env-default:"redis://"`
	Username string `yaml:"username" env:"USERNAME" env-default:""`
	Password string `yaml:"password" env:"PASSWORD" env-default:""`
	Address  string `yaml:"address"  env:"ADDRESS"  env-default:"localhost"`
	Port     int    `yaml:"port"     env:"PORT"     env-default:"6379"`
	DB       int    `yaml:"db"       env:"DB"       env-default:"0"`
}

type DatabaseConfig struct {
	Address  string `yaml:"address"  env:"ADDRESS"  env-default:"localhost"`
	Port     int    `yaml:"port"     env:"PORT"     env-default:"5432"`
	Username string `yaml:"username" env:"USERNAME" env-default:""`
	Password string `yaml:"password" env:"PASSWORD" env-default:""`
	DBName   string `yaml:"db_name"  env:"DB_NAME"  env-default:""`
}

type HTTPServerConfig struct {
	Address      string        `yaml:"address"       env:"ADDRESS"       env-default:":8080"`
	ReadTimeout  time.Duration `yaml:"read_timeout"  env:"READ_TIMEOUT"  env-default:"10s"`
	WriteTimeout time.Duration `yaml:"write_timeout" env:"WRITE_TIMEOUT" env-default:"10s"`
	IdleTimeout  time.Duration `yaml:"idle_timeout"  env:"IDLE_TIMEOUT"  env-default:"120s"`
}

func Load(envFile string) (*Config, error) {
	_ = godotenv.Load(envFile)

	cfg := &Config{}
	if err := cleanenv.ReadEnv(cfg); err != nil {
		return nil, fmt.Errorf("read env: %w", err)
	}
	return cfg, nil
}

func (r *RedisConfig) URL() string {
	url := r.Schema
	if r.Username != "" || r.Password != "" {
		if r.Username != "" {
			url += r.Username
		}
		if r.Password != "" {
			url += ":" + r.Password
		}
		url += "@"
	}
	url += r.Address + ":" + strconv.Itoa(r.Port)
	url += "/" + strconv.Itoa(r.DB)
	return url
}

func (d *DatabaseConfig) ConnectionString() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=disable",
		d.Address, d.Port, d.Username, d.Password, d.DBName,
	)
}

func removePort(address string) string {
	parts := strings.Split(address, ":")
	if len(parts) > 1 && !strings.Contains(address, "@") {
		return parts[0]
	}
	return address
}
