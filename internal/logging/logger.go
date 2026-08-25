package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

func ParseLevel(lvl string) Level {
	switch strings.ToLower(strings.TrimSpace(lvl)) {
	case "debug":
		return LevelDebug
	case "warn", "warning":
		return LevelWarn
	case "error":
		return LevelError
	default:
		return LevelInfo
	}
}

type Logger struct {
	mu     sync.Mutex
	out    io.Writer
	level  Level
	format string
}

var defaultLogger = New(os.Stdout, LevelInfo, "json")

func New(out io.Writer, level Level, format string) *Logger {
	return &Logger{
		out:    out,
		level:  level,
		format: format,
	}
}

func SetDefault(l *Logger) {
	defaultLogger = l
}

func GetDefault() *Logger {
	return defaultLogger
}

type Fields map[string]interface{}

// sanitizeValue masks sensitive keys such as webhooks, passwords, tokens
func sanitizeValue(key string, val interface{}) interface{} {
	k := strings.ToLower(key)
	if strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token") {
		return "[REDACTED]"
	}
	if strings.Contains(k, "webhook") {
		if str, ok := val.(string); ok && len(str) > 25 {
			return str[:20] + "...[REDACTED]"
		}
		return "[REDACTED]"
	}
	return val
}

func (l *Logger) log(level Level, levelStr, msg string, fields Fields) {
	if level < l.level {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	data := make(map[string]interface{}, len(fields)+3)
	data["time"] = time.Now().UTC().Format(time.RFC3339Nano)
	data["level"] = levelStr
	data["msg"] = msg

	for k, v := range fields {
		data[k] = sanitizeValue(k, v)
	}

	if l.format == "json" {
		bytes, err := json.Marshal(data)
		if err == nil {
			fmt.Fprintln(l.out, string(bytes))
			return
		}
	}

	// Plain text format fallback
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[%s] %s: %s", data["time"], levelStr, msg))
	for k, v := range fields {
		b.WriteString(fmt.Sprintf(" %s=%v", k, sanitizeValue(k, v)))
	}
	fmt.Fprintln(l.out, b.String())
}

func (l *Logger) Debug(msg string, fields ...Fields) {
	l.log(LevelDebug, "DEBUG", msg, mergeFields(fields))
}

func (l *Logger) Info(msg string, fields ...Fields) {
	l.log(LevelInfo, "INFO", msg, mergeFields(fields))
}

func (l *Logger) Warn(msg string, fields ...Fields) {
	l.log(LevelWarn, "WARN", msg, mergeFields(fields))
}

func (l *Logger) Error(msg string, fields ...Fields) {
	l.log(LevelError, "ERROR", msg, mergeFields(fields))
}

func mergeFields(fields []Fields) Fields {
	if len(fields) == 0 {
		return Fields{}
	}
	merged := make(Fields)
	for _, f := range fields {
		for k, v := range f {
			merged[k] = v
		}
	}
	return merged
}

func Debug(msg string, fields ...Fields) { defaultLogger.Debug(msg, fields...) }
func Info(msg string, fields ...Fields)  { defaultLogger.Info(msg, fields...) }
func Warn(msg string, fields ...Fields)  { defaultLogger.Warn(msg, fields...) }
func Error(msg string, fields ...Fields) { defaultLogger.Error(msg, fields...) }

type ctxKey struct{}

func WithContext(ctx context.Context, fields Fields) context.Context {
	existing, _ := ctx.Value(ctxKey{}).(Fields)
	merged := make(Fields)
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range fields {
		merged[k] = v
	}
	return context.WithValue(ctx, ctxKey{}, merged)
}

func FromContext(ctx context.Context) Fields {
	if f, ok := ctx.Value(ctxKey{}).(Fields); ok {
		return f
	}
	return Fields{}
}
