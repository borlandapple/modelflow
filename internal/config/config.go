// Package config loads and validates ModelFlow AI configuration from layered sources.
// See docs/01-architecture/05-系统配置与环境变量规范.md
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the top-level configuration struct.
type Config struct {
	Server         ServerConfig         `mapstructure:"server"`
	Database       DatabaseConfig       `mapstructure:"database"`
	Queue          QueueConfig          `mapstructure:"queue"`
	Auth           AuthConfig           `mapstructure:"auth"`
	Crypto         CryptoConfig         `mapstructure:"crypto"`
	Ollama         OllamaConfig         `mapstructure:"ollama"`
	Observability  ObservabilityConfig  `mapstructure:"observability"`
	Logging        LoggingConfig        `mapstructure:"logging"`
	Security       SecurityConfig       `mapstructure:"security"`
	Feature        FeatureConfig        `mapstructure:"feature"`
	Sandbox        SandboxConfig        `mapstructure:"sandbox"`
	ResponseCache  ResponseCacheConfig  `mapstructure:"response_cache"`
	ProviderRetry  ProviderRetryConfig  `mapstructure:"provider_retry"`
	RouterLearning RouterLearningConfig `mapstructure:"router_learning"`
	Alert          AlertConfig          `mapstructure:"alert"`
}

// AlertConfig 控制成本/质量告警评估器（默认关闭）。
type AlertConfig struct {
	Enabled         bool          `mapstructure:"enabled"`
	EvalInterval    time.Duration `mapstructure:"eval_interval"`
	WebhookTimeout  time.Duration `mapstructure:"webhook_timeout"`
	AutoSeedDefault bool          `mapstructure:"auto_seed_default"`
}

// RouterLearningConfig 控制 AUTO 路由的在线学习（UCB 探索-利用）。
// 默认关闭；开启后静态质量分仍是冷启动先验，样本达标才允许偏离。
type RouterLearningConfig struct {
	Enabled       bool    `mapstructure:"enabled"`
	ExploreRatio  float64 `mapstructure:"explore_ratio"`
	MinSamples    int     `mapstructure:"min_samples"`
	UCBScale      float64 `mapstructure:"ucb_scale"`
	RewardQuality float64 `mapstructure:"reward_quality"`
	RewardCost    float64 `mapstructure:"reward_cost"`
	RewardLatency float64 `mapstructure:"reward_latency"`
	LockedModels  string  `mapstructure:"locked_models"` // 逗号分隔的模型 ID；不参与探索扰动
}

// ResponseCacheConfig 控制网关精确响应缓存。
type ResponseCacheConfig struct {
	Enabled bool          `mapstructure:"enabled"`
	TTL     time.Duration `mapstructure:"ttl"`
}

// ProviderRetryConfig 控制 Provider 出站重试（指数退避 + full jitter）。
type ProviderRetryConfig struct {
	MaxAttempts int           `mapstructure:"max_attempts"`
	BaseDelay   time.Duration `mapstructure:"base_delay"`
	MaxDelay    time.Duration `mapstructure:"max_delay"`
}

type ServerConfig struct {
	Addr                    string        `mapstructure:"addr"`
	ReadTimeout             time.Duration `mapstructure:"read_timeout"`
	WriteTimeout            time.Duration `mapstructure:"write_timeout"`
	IdleTimeout             time.Duration `mapstructure:"idle_timeout"`
	MaxRequestBody          int           `mapstructure:"max_request_body"`
	RateLimitGlobal         int           `mapstructure:"rate_limit_global"`
	RateLimitPerKey         int           `mapstructure:"rate_limit_per_key"`
	MaxConcurrentRequests   int           `mapstructure:"max_concurrent_requests"`
	ConcurrencyQueueTimeout time.Duration `mapstructure:"concurrency_queue_timeout"`
}

type DatabaseConfig struct {
	Host        string        `mapstructure:"host"`
	Port        int           `mapstructure:"port"`
	Name        string        `mapstructure:"name"`
	User        string        `mapstructure:"user"`
	Password    string        `mapstructure:"password"`
	SSLMode     string        `mapstructure:"ssl_mode"`
	MaxOpen     int           `mapstructure:"max_open"`
	MaxIdle     int           `mapstructure:"max_idle"`
	MaxLifetime time.Duration `mapstructure:"max_lifetime"`
	AutoMigrate bool          `mapstructure:"auto_migrate"`
}

type QueueConfig struct {
	PollInterval time.Duration `mapstructure:"poll_interval"`
	Concurrency  int           `mapstructure:"concurrency"`
	// MetricsAddr 是 Worker 的 Prometheus /metrics 监听地址；空字符串表示禁用。
	// 默认 :9091，复用 MOMELFLOW_METRICS_ENABLED / MOMELFLOW_METRICS_TOKEN 的开关与鉴权语义。
	MetricsAddr string `mapstructure:"metrics_addr"`
}

type AuthConfig struct {
	JWTSecret  string        `mapstructure:"jwt_secret"`
	AccessTTL  time.Duration `mapstructure:"access_ttl"`
	RefreshTTL time.Duration `mapstructure:"refresh_ttl"`
	Issuer     string        `mapstructure:"issuer"`
	// Cookie 承载 refresh token（P0-4）。本地 HTTP 开发可将 secure 置 false。
	CookieSecure   bool   `mapstructure:"cookie_secure"`
	CookieSameSite string `mapstructure:"cookie_same_site"`
	CookieDomain   string `mapstructure:"cookie_domain"`
	// Argon2id 口令哈希参数（P2-7）；历史 bcrypt 哈希在登录时兼容并静默升级。
	PasswordArgon2MemoryKiB   int `mapstructure:"password_argon2_memory_kib"`
	PasswordArgon2Iterations  int `mapstructure:"password_argon2_iterations"`
	PasswordArgon2Parallelism int `mapstructure:"password_argon2_parallelism"`
}

type CryptoConfig struct {
	MasterKey    string `mapstructure:"master_key"`
	EnableAtRest bool   `mapstructure:"enable_at_rest"`
}

type OllamaConfig struct {
	BaseURL string        `mapstructure:"base_url"`
	Timeout time.Duration `mapstructure:"timeout"`
	Enabled bool          `mapstructure:"enabled"`
}

type ObservabilityConfig struct {
	OTelEnabled     bool    `mapstructure:"otel_enabled"`
	OTelEndpoint    string  `mapstructure:"otel_endpoint"`
	OTelSampleRate  float64 `mapstructure:"otel_sample_rate"`
	OTelServiceName string  `mapstructure:"otel_service_name"`
	MetricsEnabled  bool    `mapstructure:"metrics_enabled"`
	MetricsPath     string  `mapstructure:"metrics_path"`
	// MetricsToken 非空时 /metrics 要求 Authorization: Bearer <token>（F2-10）。
	MetricsToken string `mapstructure:"metrics_token"`
}

type LoggingConfig struct {
	Level    string `mapstructure:"level"`
	Format   string `mapstructure:"format"`
	Output   string `mapstructure:"output"`
	FilePath string `mapstructure:"file_path"`
}

type SecurityConfig struct {
	CORSAllowOrigins string `mapstructure:"cors_allow_origins"`
	// L-1：PasswordPepper 曾定义但从未参与 Argon2id 哈希，属"声明未落实"的
	// 误导性配置项，已移除。如未来要实现 pepper，须做存量哈希双格式兼容，
	// 不可直接叠加到 IDKey 输入（否则所有存量口令失效）。
	// AdminAuthEnforced 控制 /api/v1/* 是否强制 JWT（P09）。
	// 关闭时中间件仅解析不拒绝，兼容未带令牌的开发冒烟。
	AdminAuthEnforced bool `mapstructure:"admin_auth_enforced"`

	// DevMode 允许迁移种子写入的开发凭据生效（F0-3）。
	// 默认 false：dev API Key 即使被 seed 到库中也不得用于鉴权；
	// 仅本地开发（Windows 启动器 / 基础 compose）显式开启。
	DevMode bool `mapstructure:"dev_mode"`
}

type FeatureConfig struct {
	PromptOptimization   bool `mapstructure:"prompt_optimization"`
	IntelligentOptimizer bool `mapstructure:"intelligent_optimizer"`
	// StructuredPromptRewrite 控制 AUTO 主链路是否先用本地 AI 把用户输入改写成
	// 五段式结构化 Prompt 再路由（默认开启）。总开关 PromptOptimization 关闭时同样跳过。
	StructuredPromptRewrite bool `mapstructure:"structured_prompt_rewrite"`
	// StructuredPromptTimeoutMs 是结构化改写的最大耗时；超时降级原文。
	StructuredPromptTimeoutMs int  `mapstructure:"structured_prompt_timeout_ms"`
	QualityEngine             bool `mapstructure:"quality_engine"`
	CodeSandbox               bool `mapstructure:"code_sandbox"`
	AutoBudget                bool `mapstructure:"auto_budget"`
	StreamUpgrade             bool `mapstructure:"stream_upgrade"`
	// JudgeEnabled 打开 LLM Judge 语义评估（P1-1），默认关闭。
	JudgeEnabled bool `mapstructure:"judge_enabled"`
	// JudgeModelHint 指定 Judge 用的注册表模型 ID/外部 ID；空串时选可用的健康模型。
	JudgeModelHint string `mapstructure:"judge_model_hint"`
	// PrivacyEnforced 打开 AUTO 路由隐私硬约束（P1-4），默认关闭以保持既有路由行为。
	// 开启后：敏感请求（metadata 标记）在租户禁止云端时被硬过滤，决策日志记录 filtered_by=privacy。
	PrivacyEnforced bool `mapstructure:"privacy_enforced"`
	// ComplexityCloudEnabled 打开任务事前升云：复杂度等级为 complex，或 8 维 Score/置信度
	// 达标时，云候选优先于本地候选（见 MOMELFLOW_COMPLEXITY_CLOUD_*），默认开启。
	ComplexityCloudEnabled bool `mapstructure:"complexity_cloud_enabled"`
	// ComplexityCloudScoreThreshold 是触发升云的最低 8 维评分（0-100）。
	// 语义类任务（推理/领域问答）的规则评分天然偏低，阈值过高会漏掉真正需要云模型的任务。
	ComplexityCloudScoreThreshold float64 `mapstructure:"complexity_cloud_score_threshold"`
	// ComplexityCloudMinConfidence 是 Score 达标路径的最低置信度（0-1）。
	// 规则评分对弱关键词的置信度天然只有 0.1-0.2，设太高会让 score 路径形同虚设；
	// complex 等级走独立触发条件，不受本门槛限制。
	ComplexityCloudMinConfidence float64 `mapstructure:"complexity_cloud_min_confidence"`
}

// SandboxConfig 是 P1-2 Docker 代码沙箱的受控参数。
// 只有 Feature.CodeSandbox=true 且请求显式声明 code_language 时才会入队执行。
// 所有参数都由 Sandbox Worker 使用；Docker 权限不暴露给 API 服务或执行代码。
type SandboxConfig struct {
	DockerBinary   string        `mapstructure:"docker_binary"`
	ImageGo        string        `mapstructure:"image_go"`
	ImagePython    string        `mapstructure:"image_python"`
	ImageNode      string        `mapstructure:"image_node"`
	Timeout        time.Duration `mapstructure:"timeout"`
	MemoryMB       int           `mapstructure:"memory_mb"`
	CPUs           float64       `mapstructure:"cpus"`
	PIDs           int           `mapstructure:"pids"`
	MaxOutputBytes int64         `mapstructure:"max_output_bytes"`
	MaxSourceBytes int           `mapstructure:"max_source_bytes"`
}

// Load loads configuration with defaults -> env vars.
func Load() (*Config, error) {
	cfg := &Config{}
	setDefaults(cfg)
	bindEnv(cfg)
	if err := validate(cfg); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
}

func setDefaults(cfg *Config) {
	cfg.Server.Addr = ":8080"
	cfg.Server.ReadTimeout = 30 * time.Second
	cfg.Server.WriteTimeout = 60 * time.Second
	cfg.Server.IdleTimeout = 120 * time.Second
	cfg.Server.MaxRequestBody = 10 * 1024 * 1024
	cfg.Server.RateLimitGlobal = 1000
	cfg.Server.RateLimitPerKey = 100
	// 0 = 禁用全局并发闸门（保持旧行为），按需开启。
	cfg.Server.MaxConcurrentRequests = 0
	cfg.Server.ConcurrencyQueueTimeout = 2 * time.Second

	cfg.Database.Host = "localhost"
	cfg.Database.Port = 5432
	cfg.Database.Name = "modelflow"
	cfg.Database.User = "modelflow"
	cfg.Database.SSLMode = "disable"
	cfg.Database.MaxOpen = 50
	cfg.Database.MaxIdle = 10
	cfg.Database.MaxLifetime = 30 * time.Second
	cfg.Database.AutoMigrate = true

	cfg.Queue.PollInterval = 5 * time.Second
	cfg.Queue.Concurrency = 4
	cfg.Queue.MetricsAddr = ":9091"

	cfg.Auth.AccessTTL = 24 * time.Hour
	cfg.Auth.RefreshTTL = 7 * 24 * time.Hour
	cfg.Auth.Issuer = "modelflow"
	cfg.Auth.CookieSecure = true
	cfg.Auth.CookieSameSite = "Strict"
	cfg.Auth.PasswordArgon2MemoryKiB = 64 * 1024
	cfg.Auth.PasswordArgon2Iterations = 3
	cfg.Auth.PasswordArgon2Parallelism = 2

	cfg.Crypto.EnableAtRest = true

	cfg.Ollama.BaseURL = "http://localhost:11434"
	cfg.Ollama.Timeout = 300 * time.Second

	cfg.Observability.OTelSampleRate = 0.1
	cfg.Observability.OTelServiceName = "modelflow-api"
	// OTLP/HTTP JSON 端点默认值；normalizeEndpoint 会补齐 /v1/traces。
	cfg.Observability.OTelEndpoint = "http://localhost:4318/v1/traces"
	cfg.Observability.MetricsEnabled = true
	cfg.Observability.MetricsPath = "/metrics"

	cfg.Logging.Level = "info"
	cfg.Logging.Format = "json"
	cfg.Logging.Output = "stdout"
	cfg.Logging.FilePath = "logs/modelflow.log"

	cfg.Security.CORSAllowOrigins = "*"
	cfg.Security.AdminAuthEnforced = true

	cfg.Feature.PromptOptimization = true
	cfg.Feature.IntelligentOptimizer = true
	cfg.Feature.StructuredPromptRewrite = true
	cfg.Feature.StructuredPromptTimeoutMs = 15000
	cfg.Feature.QualityEngine = true
	cfg.Feature.CodeSandbox = false
	cfg.Feature.AutoBudget = true
	cfg.Feature.StreamUpgrade = false
	cfg.Feature.JudgeEnabled = false
	cfg.Feature.JudgeModelHint = ""
	cfg.Feature.PrivacyEnforced = false
	// 任务升云默认开启：无可用云候选时自动降级本地，产生云费用前需确保已配置预算。
	cfg.Feature.ComplexityCloudEnabled = true
	// 阈值按实测校准（见 internal/router/algorithm/complexity_scorer.go 的分布）：
	// 短问答约 9 分 / conf 0.096，语义复杂任务（纯推理 23、医疗分析 26、多步骤 29）
	// conf 仅 0.14-0.54，代码+JSON+多步 52.5 分 / conf 0.84。
	// score>=20 或 等级=complex 即升云；confidence 0.10 只用于过滤无信号噪声。
	cfg.Feature.ComplexityCloudScoreThreshold = 20
	cfg.Feature.ComplexityCloudMinConfidence = 0.10

	cfg.Sandbox.DockerBinary = "docker"
	cfg.Sandbox.ImageGo = "modelflow-sandbox-go:1.0"
	cfg.Sandbox.ImagePython = "modelflow-sandbox-python:1.0"
	cfg.Sandbox.ImageNode = "modelflow-sandbox-node:1.0"
	cfg.Sandbox.Timeout = 60 * time.Second
	cfg.Sandbox.MemoryMB = 1024
	cfg.Sandbox.CPUs = 1
	cfg.Sandbox.PIDs = 64
	cfg.Sandbox.MaxOutputBytes = 32 << 10
	cfg.Sandbox.MaxSourceBytes = 128 << 10

	// 响应缓存默认关闭；开启后缓存命中跳过整条记账链路。
	cfg.ResponseCache.Enabled = false
	cfg.ResponseCache.TTL = 10 * time.Minute

	// 出站重试默认 2 次（共 3 次尝试），200ms 起步、上限 5s。
	cfg.ProviderRetry.MaxAttempts = 2
	cfg.ProviderRetry.BaseDelay = 200 * time.Millisecond
	cfg.ProviderRetry.MaxDelay = 5 * time.Second

	// 在线学习默认关闭；10% 探索、5 样本门槛、UCB 系数 1、奖励 0.5/0.25/0.25。
	cfg.RouterLearning.Enabled = false
	cfg.RouterLearning.ExploreRatio = 0.10
	cfg.RouterLearning.MinSamples = 5
	cfg.RouterLearning.UCBScale = 1
	cfg.RouterLearning.RewardQuality = 0.5
	cfg.RouterLearning.RewardCost = 0.25
	cfg.RouterLearning.RewardLatency = 0.25

	// 告警默认关闭；评估间隔 1 分钟、Webhook 超时 5 秒、自动播种默认规则开启。
	cfg.Alert.Enabled = false
	cfg.Alert.EvalInterval = time.Minute
	cfg.Alert.WebhookTimeout = 5 * time.Second
	cfg.Alert.AutoSeedDefault = true
}

func bindEnv(cfg *Config) {
	// Server
	envString("MOMELFLOW_SERVER_ADDR", &cfg.Server.Addr)
	envDuration("MOMELFLOW_SERVER_READ_TIMEOUT", &cfg.Server.ReadTimeout)
	envDuration("MOMELFLOW_SERVER_WRITE_TIMEOUT", &cfg.Server.WriteTimeout)
	envDuration("MOMELFLOW_SERVER_IDLE_TIMEOUT", &cfg.Server.IdleTimeout)
	envInt("MOMELFLOW_SERVER_MAX_REQUEST_BODY", &cfg.Server.MaxRequestBody)
	envInt("MOMELFLOW_SERVER_RATE_LIMIT_GLOBAL", &cfg.Server.RateLimitGlobal)
	envInt("MOMELFLOW_SERVER_RATE_LIMIT_PER_KEY", &cfg.Server.RateLimitPerKey)
	envInt("MOMELFLOW_SERVER_MAX_CONCURRENT_REQUESTS", &cfg.Server.MaxConcurrentRequests)
	envDuration("MOMELFLOW_SERVER_CONCURRENCY_QUEUE_TIMEOUT", &cfg.Server.ConcurrencyQueueTimeout)

	// Database
	envString("MOMELFLOW_DATABASE_HOST", &cfg.Database.Host)
	envInt("MOMELFLOW_DATABASE_PORT", &cfg.Database.Port)
	envString("MOMELFLOW_DATABASE_NAME", &cfg.Database.Name)
	envString("MOMELFLOW_DATABASE_USER", &cfg.Database.User)
	envString("MOMELFLOW_DATABASE_PASSWORD", &cfg.Database.Password)
	envString("MOMELFLOW_DATABASE_SSL_MODE", &cfg.Database.SSLMode)
	envInt("MOMELFLOW_DATABASE_MAX_OPEN", &cfg.Database.MaxOpen)
	envInt("MOMELFLOW_DATABASE_MAX_IDLE", &cfg.Database.MaxIdle)
	envDuration("MOMELFLOW_DATABASE_MAX_LIFETIME", &cfg.Database.MaxLifetime)
	envBool("MOMELFLOW_DATABASE_AUTO_MIGRATE", &cfg.Database.AutoMigrate)

	// Queue (Worker)
	envDuration("MOMELFLOW_QUEUE_POLL_INTERVAL", &cfg.Queue.PollInterval)
	envInt("MOMELFLOW_QUEUE_CONCURRENCY", &cfg.Queue.Concurrency)
	envString("MOMELFLOW_WORKER_METRICS_ADDR", &cfg.Queue.MetricsAddr)

	// Auth
	envString("MOMELFLOW_AUTH_JWT_SECRET", &cfg.Auth.JWTSecret)
	envDuration("MOMELFLOW_AUTH_ACCESS_TTL", &cfg.Auth.AccessTTL)
	envDuration("MOMELFLOW_AUTH_REFRESH_TTL", &cfg.Auth.RefreshTTL)
	envString("MOMELFLOW_AUTH_ISSUER", &cfg.Auth.Issuer)
	envBool("MOMELFLOW_AUTH_COOKIE_SECURE", &cfg.Auth.CookieSecure)
	envString("MOMELFLOW_AUTH_COOKIE_SAME_SITE", &cfg.Auth.CookieSameSite)
	envString("MOMELFLOW_AUTH_COOKIE_DOMAIN", &cfg.Auth.CookieDomain)
	envInt("MOMELFLOW_AUTH_PASSWORD_ARGON2_MEMORY_KIB", &cfg.Auth.PasswordArgon2MemoryKiB)
	envInt("MOMELFLOW_AUTH_PASSWORD_ARGON2_ITERATIONS", &cfg.Auth.PasswordArgon2Iterations)
	envInt("MOMELFLOW_AUTH_PASSWORD_ARGON2_PARALLELISM", &cfg.Auth.PasswordArgon2Parallelism)

	// Crypto
	envString("MOMELFLOW_CRYPTO_MASTER_KEY", &cfg.Crypto.MasterKey)
	envBool("MOMELFLOW_CRYPTO_ENABLE_AT_REST", &cfg.Crypto.EnableAtRest)

	// Ollama
	envString("MOMELFLOW_OLLAMA_BASE_URL", &cfg.Ollama.BaseURL)
	envDuration("MOMELFLOW_OLLAMA_TIMEOUT", &cfg.Ollama.Timeout)
	envBool("MOMELFLOW_OLLAMA_ENABLED", &cfg.Ollama.Enabled)

	// Observability
	envBool("MOMELFLOW_OTEL_ENABLED", &cfg.Observability.OTelEnabled)
	envString("MOMELFLOW_OTEL_ENDPOINT", &cfg.Observability.OTelEndpoint)
	envFloat("MOMELFLOW_OTEL_SAMPLE_RATE", &cfg.Observability.OTelSampleRate)
	envString("MOMELFLOW_OTEL_SERVICE_NAME", &cfg.Observability.OTelServiceName)

	// Logging
	envString("MOMELFLOW_LOG_LEVEL", &cfg.Logging.Level)
	envString("MOMELFLOW_LOG_FORMAT", &cfg.Logging.Format)
	envString("MOMELFLOW_LOG_OUTPUT", &cfg.Logging.Output)
	envString("MOMELFLOW_LOG_FILE_PATH", &cfg.Logging.FilePath)
	// Observability metrics endpoint (P2-1).
	envBool("MOMELFLOW_METRICS_ENABLED", &cfg.Observability.MetricsEnabled)
	envString("MOMELFLOW_METRICS_PATH", &cfg.Observability.MetricsPath)
	envString("MOMELFLOW_METRICS_TOKEN", &cfg.Observability.MetricsToken)

	// Security
	envString("MOMELFLOW_SECURITY_CORS_ALLOW_ORIGINS", &cfg.Security.CORSAllowOrigins)
	envBool("MOMELFLOW_SECURITY_ADMIN_AUTH_ENFORCED", &cfg.Security.AdminAuthEnforced)
	envBool("MOMELFLOW_SECURITY_DEV_MODE", &cfg.Security.DevMode)

	// Feature flags
	envBool("MOMELFLOW_FEATURE_PROMPT_OPTIMIZATION", &cfg.Feature.PromptOptimization)
	envBool("MOMELFLOW_FEATURE_INTELLIGENT_OPTIMIZER", &cfg.Feature.IntelligentOptimizer)
	envBool("MOMELFLOW_FEATURE_STRUCTURED_PROMPT_REWRITE", &cfg.Feature.StructuredPromptRewrite)
	envInt("MOMELFLOW_STRUCTURED_PROMPT_TIMEOUT_MS", &cfg.Feature.StructuredPromptTimeoutMs)
	envBool("MOMELFLOW_FEATURE_QUALITY_ENGINE", &cfg.Feature.QualityEngine)
	envBool("MOMELFLOW_FEATURE_CODE_SANDBOX", &cfg.Feature.CodeSandbox)
	envBool("MOMELFLOW_FEATURE_AUTO_BUDGET", &cfg.Feature.AutoBudget)
	envBool("MOMELFLOW_FEATURE_STREAM_UPGRADE", &cfg.Feature.StreamUpgrade)
	envBool("MOMELFLOW_FEATURE_JUDGE_ENABLED", &cfg.Feature.JudgeEnabled)
	envString("MOMELFLOW_FEATURE_JUDGE_MODEL", &cfg.Feature.JudgeModelHint)
	envBool("MOMELFLOW_FEATURE_PRIVACY_ENFORCED", &cfg.Feature.PrivacyEnforced)
	envBool("MOMELFLOW_FEATURE_COMPLEXITY_CLOUD", &cfg.Feature.ComplexityCloudEnabled)
	envFloat("MOMELFLOW_COMPLEXITY_CLOUD_SCORE_THRESHOLD", &cfg.Feature.ComplexityCloudScoreThreshold)
	envFloat("MOMELFLOW_COMPLEXITY_CLOUD_MIN_CONFIDENCE", &cfg.Feature.ComplexityCloudMinConfidence)

	// P1-2 Code Sandbox（仅 Sandbox Worker 消费）
	envString("MOMELFLOW_SANDBOX_DOCKER", &cfg.Sandbox.DockerBinary)
	envString("MOMELFLOW_SANDBOX_IMAGE_GO", &cfg.Sandbox.ImageGo)
	envString("MOMELFLOW_SANDBOX_IMAGE_PYTHON", &cfg.Sandbox.ImagePython)
	envString("MOMELFLOW_SANDBOX_IMAGE_NODE", &cfg.Sandbox.ImageNode)
	envDuration("MOMELFLOW_SANDBOX_TIMEOUT", &cfg.Sandbox.Timeout)
	envInt("MOMELFLOW_SANDBOX_MEMORY_MB", &cfg.Sandbox.MemoryMB)
	envFloat("MOMELFLOW_SANDBOX_CPUS", &cfg.Sandbox.CPUs)
	envInt("MOMELFLOW_SANDBOX_PIDS", &cfg.Sandbox.PIDs)
	envInt64("MOMELFLOW_SANDBOX_MAX_OUTPUT_BYTES", &cfg.Sandbox.MaxOutputBytes)
	envInt("MOMELFLOW_SANDBOX_MAX_SOURCE_BYTES", &cfg.Sandbox.MaxSourceBytes)

	// Response cache
	envBool("MOMELFLOW_RESPONSE_CACHE_ENABLED", &cfg.ResponseCache.Enabled)
	envDuration("MOMELFLOW_RESPONSE_CACHE_TTL", &cfg.ResponseCache.TTL)

	// Provider retry
	envInt("MOMELFLOW_PROVIDER_RETRY_MAX_ATTEMPTS", &cfg.ProviderRetry.MaxAttempts)
	envDuration("MOMELFLOW_PROVIDER_RETRY_BASE_DELAY", &cfg.ProviderRetry.BaseDelay)
	envDuration("MOMELFLOW_PROVIDER_RETRY_MAX_DELAY", &cfg.ProviderRetry.MaxDelay)

	// Router online learning
	envBool("MOMELFLOW_ROUTER_LEARNING_ENABLED", &cfg.RouterLearning.Enabled)
	envFloat("MOMELFLOW_ROUTER_LEARNING_EXPLORE_RATIO", &cfg.RouterLearning.ExploreRatio)
	envInt("MOMELFLOW_ROUTER_LEARNING_MIN_SAMPLES", &cfg.RouterLearning.MinSamples)
	envFloat("MOMELFLOW_ROUTER_LEARNING_UCB_SCALE", &cfg.RouterLearning.UCBScale)
	envFloat("MOMELFLOW_ROUTER_LEARNING_REWARD_QUALITY", &cfg.RouterLearning.RewardQuality)
	envFloat("MOMELFLOW_ROUTER_LEARNING_REWARD_COST", &cfg.RouterLearning.RewardCost)
	envFloat("MOMELFLOW_ROUTER_LEARNING_REWARD_LATENCY", &cfg.RouterLearning.RewardLatency)
	envString("MOMELFLOW_ROUTER_LEARNING_LOCKED_MODELS", &cfg.RouterLearning.LockedModels)

	// Alerting
	envBool("MOMELFLOW_ALERT_ENABLED", &cfg.Alert.Enabled)
	envDuration("MOMELFLOW_ALERT_EVAL_INTERVAL", &cfg.Alert.EvalInterval)
	envDuration("MOMELFLOW_ALERT_WEBHOOK_TIMEOUT", &cfg.Alert.WebhookTimeout)
	envBool("MOMELFLOW_ALERT_AUTO_SEED_DEFAULT", &cfg.Alert.AutoSeedDefault)
}

func validate(cfg *Config) error {
	if cfg.Server.Addr == "" {
		return fmt.Errorf("server.addr must not be empty")
	}
	if !strings.HasPrefix(cfg.Server.Addr, ":") && !strings.Contains(cfg.Server.Addr, ":") {
		return fmt.Errorf("server.addr must be ':port' or 'host:port'")
	}
	if cfg.Server.MaxConcurrentRequests < 0 {
		return fmt.Errorf("server.max_concurrent_requests must be >= 0")
	}
	if cfg.Server.ConcurrencyQueueTimeout < 0 {
		return fmt.Errorf("server.concurrency_queue_timeout must be >= 0")
	}
	// 零值表示调用方自行构造的 Config（单测常见），跳过校验；
	// 正式 Load() 经过 setDefaults，这些字段总是正数。
	if cfg.ResponseCache.TTL < 0 {
		return fmt.Errorf("response_cache.ttl must be >= 0")
	}
	if cfg.ProviderRetry.MaxAttempts < 0 || cfg.ProviderRetry.MaxAttempts > 5 {
		return fmt.Errorf("provider_retry.max_attempts must be between 0 and 5")
	}
	if cfg.ProviderRetry.BaseDelay < 0 || cfg.ProviderRetry.MaxDelay < 0 ||
		(cfg.ProviderRetry.BaseDelay > 0 && cfg.ProviderRetry.MaxDelay > 0 &&
			cfg.ProviderRetry.MaxDelay < cfg.ProviderRetry.BaseDelay) {
		return fmt.Errorf("provider_retry delays must be >= 0 and max_delay >= base_delay")
	}
	// 零值（单测直接构造 Config）视为未配置，交给 setDefaults / SetLearning 回退。
	if cfg.RouterLearning.ExploreRatio < 0 || cfg.RouterLearning.ExploreRatio > 1 {
		return fmt.Errorf("router_learning.explore_ratio must be between 0 and 1")
	}
	if cfg.RouterLearning.MinSamples < 0 || cfg.RouterLearning.UCBScale < 0 {
		return fmt.Errorf("router_learning min_samples and ucb_scale must be >= 0")
	}
	if cfg.RouterLearning.RewardQuality < 0 || cfg.RouterLearning.RewardCost < 0 ||
		cfg.RouterLearning.RewardLatency < 0 {
		return fmt.Errorf("router_learning reward weights must be >= 0")
	}
	// OTel 采样率零值（单测直接构造）视为未配置；启用时必须给 endpoint。
	if cfg.Observability.OTelSampleRate < 0 || cfg.Observability.OTelSampleRate > 1 {
		return fmt.Errorf("observability.otel_sample_rate must be between 0 and 1")
	}
	if cfg.Observability.OTelEnabled && strings.TrimSpace(cfg.Observability.OTelEndpoint) == "" {
		return fmt.Errorf("observability.otel_endpoint must be set when otel_enabled=true")
	}
	// 告警周期与超时零值（单测直接构造）视为未配置，跳过校验。
	if cfg.Alert.EvalInterval < 0 || cfg.Alert.WebhookTimeout < 0 {
		return fmt.Errorf("alert intervals must be >= 0")
	}

	// JWT 与主密钥的格式校验与运行环境无关：弱密钥在开发环境也会留下伪造令牌的隐患。
	if cfg.Auth.JWTSecret != "" && len(cfg.Auth.JWTSecret) < 32 {
		return fmt.Errorf("auth jwt_secret must be at least 32 bytes")
	}
	if cfg.Crypto.MasterKey != "" {
		decoded, err := base64.StdEncoding.DecodeString(cfg.Crypto.MasterKey)
		if err != nil || len(decoded) != 32 {
			return fmt.Errorf("crypto master_key must be base64 of exactly 32 bytes")
		}
	}

	if isProduction(cfg) {
		if cfg.Database.Password == "" {
			return fmt.Errorf("database password must be set in production")
		}
		if cfg.Auth.JWTSecret == "" {
			return fmt.Errorf("auth jwt_secret must be set in production")
		}
		if cfg.Crypto.MasterKey == "" {
			return fmt.Errorf("crypto master_key must be set in production")
		}
		// 生产环境不得关闭管理面鉴权，也不得启用开发凭据（F0-3）。
		if !cfg.Security.AdminAuthEnforced {
			return fmt.Errorf("security.admin_auth_enforced must be true in production")
		}
		if cfg.Security.DevMode {
			return fmt.Errorf("security.dev_mode must be false in production")
		}
		// 生产环境禁止 CORS 通配符：任意站点可跨域读取已鉴权的 API 响应（F-7）。
		if cfg.Security.CORSAllowOrigins == "*" {
			return fmt.Errorf("security.cors_allow_origins must be an explicit origin list in production")
		}
		// L-3：/metrics 默认公开会泄露请求量、模型名与路由分布。生产环境若启用
		// metrics，必须设置 Bearer token；不需要 metrics 时显式关闭即可。
		if cfg.Observability.MetricsEnabled && cfg.Observability.MetricsToken == "" {
			return fmt.Errorf("observability.metrics_token must be set when metrics are enabled in production (or disable metrics)")
		}
	}
	return nil
}

// isProduction 判定生产模式：显式 GO_ENV=production 或日志级别含 prod。
func isProduction(cfg *Config) bool {
	return strings.Contains(strings.ToLower(cfg.Logging.Level), "prod") || os.Getenv("GO_ENV") == "production"
}

// --- env helpers ---

func envString(key string, target *string) {
	if v := os.Getenv(key); v != "" {
		*target = v
	}
}
func envInt(key string, target *int) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			*target = n
		}
	}
}
func envFloat(key string, target *float64) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			*target = n
		}
	}
}
func envInt64(key string, target *int64) {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			*target = n
		}
	}
}
func envBool(key string, target *bool) {
	if v := os.Getenv(key); v != "" {
		*target = strings.EqualFold(v, "true") || v == "1"
	}
}
func envDuration(key string, target *time.Duration) {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			*target = d
		}
	}
}
