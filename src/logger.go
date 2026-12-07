package src

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type LogLevel int

const (
	LevelTrace LogLevel = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
	LevelOff
)

const (
	logFileExtension  = ".log"
	logFileNameLayout = "02.01.2006-15.04.05"
)

var logLevelNames = map[LogLevel]string{
	LevelTrace: "trace",
	LevelDebug: "debug",
	LevelInfo:  "info",
	LevelWarn:  "warn",
	LevelError: "error",
	LevelOff:   "off",
}

var logLevelColors = map[LogLevel]string{
	LevelTrace: "\033[90m",
	LevelDebug: "\033[36m",
	LevelInfo:  "\033[32m",
	LevelWarn:  "\033[33m",
	LevelError: "\033[31m",
}

func ParseLogLevel(name string) (LogLevel, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "warning" {
		name = "warn"
	}
	for level, levelName := range logLevelNames {
		if levelName == name {
			return level, nil
		}
	}
	return LevelInfo, fmt.Errorf("unknown log level %q (available: trace, debug, info, warn, error, off)", name)
}

func (l LogLevel) String() string {
	return logLevelNames[l]
}

type LogOutputConfig struct {
	Enabled   *bool         `yaml:"enabled"`
	Level     string        `yaml:"level"`
	Format    string        `yaml:"format"`
	Color     *bool         `yaml:"color"`
	MaxSizeMB int           `yaml:"max_size_mb"`
	MaxFiles  int           `yaml:"max_files"`
	MaxAge    time.Duration `yaml:"max_age"`
}

func (o LogOutputConfig) IsEnabled() bool {
	return o.Enabled == nil || *o.Enabled
}

type LogConfig struct {
	Path       string            `yaml:"path"`
	Level      string            `yaml:"level"`
	TimeFormat string            `yaml:"time_format"`
	Modules    map[string]string `yaml:"modules"`
	Console    LogOutputConfig   `yaml:"console"`
	File       LogOutputConfig   `yaml:"file"`
}

type logEntry struct {
	time    time.Time
	level   LogLevel
	module  string
	account string
	message string
}

type logOutput struct {
	level  LogLevel
	json   bool
	color  bool
	writer io.Writer
}

func (o *logOutput) write(entry logEntry, timeFormat string) {
	if entry.level < o.level {
		return
	}
	if o.json {
		record := map[string]string{
			"time":    entry.time.Format(time.RFC3339),
			"level":   entry.level.String(),
			"module":  entry.module,
			"message": entry.message,
		}
		if entry.account != "" {
			record["account"] = entry.account
		}
		data, _ := json.Marshal(record)
		o.writer.Write(append(data, '\n'))
		return
	}

	level := strings.ToUpper(entry.level.String())
	if o.color {
		level = logLevelColors[entry.level] + level + "\033[0m"
	}
	var line strings.Builder
	line.WriteString("[" + entry.time.Format(timeFormat) + "] [" + level + "] [" + entry.module + "]")
	if entry.account != "" {
		line.WriteString(" [" + entry.account + "]")
	}
	line.WriteString(" " + entry.message + "\n")
	io.WriteString(o.writer, line.String())
}

type rotatingFile struct {
	dir      string
	maxSize  int64
	maxFiles int
	maxAge   time.Duration
	location *time.Location
	file     *os.File
	size     int64
}

func (r *rotatingFile) open() error {
	now := time.Now().In(r.location)
	path := filepath.Join(r.dir, now.Format(logFileNameLayout)+logFileExtension)
	for i := 1; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(r.dir, fmt.Sprintf("%s-%d%s", now.Format(logFileNameLayout), i, logFileExtension))
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	r.file = file
	r.size = 0
	r.cleanup()
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	if r.maxSize > 0 && r.size+int64(len(p)) > r.maxSize && r.size > 0 {
		r.file.Close()
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotatingFile) cleanup() {
	if r.maxFiles <= 0 && r.maxAge <= 0 {
		return
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return
	}

	type logFile struct {
		path    string
		modTime time.Time
	}
	var files []logFile
	current, _ := filepath.Abs(r.file.Name())
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != logFileExtension {
			continue
		}
		path := filepath.Join(r.dir, entry.Name())
		if abs, _ := filepath.Abs(path); abs == current {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, logFile{path: path, modTime: info.ModTime()})
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.After(files[j].modTime)
	})

	for i, file := range files {
		tooMany := r.maxFiles > 0 && i+1 >= r.maxFiles
		tooOld := r.maxAge > 0 && time.Since(file.modTime) > r.maxAge
		if tooMany || tooOld {
			os.Remove(file.path)
		}
	}
}

func (r *rotatingFile) Close() error {
	if r.file == nil {
		return nil
	}
	return r.file.Close()
}

type logSink struct {
	mu           sync.Mutex
	outputs      []*logOutput
	file         *rotatingFile
	location     *time.Location
	timeFormat   string
	defaultLevel LogLevel
	modules      map[string]LogLevel
}

var sink = &logSink{
	outputs:      []*logOutput{{level: LevelInfo, writer: os.Stdout}},
	location:     time.Local,
	timeFormat:   DefaultLogTimeFormat,
	defaultLevel: LevelInfo,
	modules:      map[string]LogLevel{},
}

func (s *logSink) enabled(module string, level LogLevel) bool {
	threshold, ok := s.modules[module]
	if !ok {
		threshold = s.defaultLevel
	}
	return level >= threshold && level != LevelOff
}

func (s *logSink) log(level LogLevel, module, account, message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.enabled(module, level) {
		return
	}
	entry := logEntry{
		time:    time.Now().In(s.location),
		level:   level,
		module:  module,
		account: account,
		message: message,
	}
	for _, output := range s.outputs {
		output.write(entry, s.timeFormat)
	}
}

func SetupLogger(cfg LogConfig, timezone string) error {
	location := resolveTimezone(timezone)

	defaultLevel, err := ParseLogLevel(valueOrDefault(cfg.Level, DefaultLogLevel))
	if err != nil {
		return err
	}
	modules := map[string]LogLevel{}
	for module, levelName := range cfg.Modules {
		level, err := ParseLogLevel(levelName)
		if err != nil {
			return fmt.Errorf("module %s: %w", module, err)
		}
		modules[strings.ToLower(module)] = level
	}

	var outputs []*logOutput
	var file *rotatingFile

	if cfg.Console.IsEnabled() {
		output, err := newLogOutput(cfg.Console, LevelTrace)
		if err != nil {
			return fmt.Errorf("console: %w", err)
		}
		output.writer = os.Stdout
		output.color = !output.json && (cfg.Console.Color == nil || *cfg.Console.Color)
		outputs = append(outputs, output)
	}

	if cfg.File.IsEnabled() {
		output, err := newLogOutput(cfg.File, LevelTrace)
		if err != nil {
			return fmt.Errorf("file: %w", err)
		}
		path := valueOrDefault(cfg.Path, DefaultLogPath)
		if err := os.MkdirAll(path, 0755); err != nil {
			return err
		}
		file = &rotatingFile{
			dir:      path,
			maxSize:  int64(cfg.File.MaxSizeMB) * 1024 * 1024,
			maxFiles: cfg.File.MaxFiles,
			maxAge:   cfg.File.MaxAge,
			location: location,
		}
		if err := file.open(); err != nil {
			return err
		}
		output.writer = file
		outputs = append(outputs, output)
	}

	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.file != nil {
		sink.file.Close()
	}
	sink.outputs = outputs
	sink.file = file
	sink.location = location
	sink.timeFormat = valueOrDefault(cfg.TimeFormat, DefaultLogTimeFormat)
	sink.defaultLevel = defaultLevel
	sink.modules = modules
	return nil
}

func newLogOutput(cfg LogOutputConfig, fallback LogLevel) (*logOutput, error) {
	output := &logOutput{level: fallback}
	if cfg.Level != "" {
		level, err := ParseLogLevel(cfg.Level)
		if err != nil {
			return nil, err
		}
		output.level = level
	}
	switch strings.ToLower(valueOrDefault(cfg.Format, DefaultLogFormat)) {
	case "text":
	case "json":
		output.json = true
	default:
		return nil, fmt.Errorf("unknown log format %q (available: text, json)", cfg.Format)
	}
	return output, nil
}

func resolveTimezone(timezone string) *time.Location {
	if timezone == "" {
		return time.Local
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		fmt.Printf("Warning: invalid timezone %q: %v, falling back to UTC\n", timezone, err)
		return time.UTC
	}
	return loc
}

func CloseLogger() {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if sink.file != nil {
		sink.file.Close()
		sink.file = nil
	}
}

var (
	mediaLog    = NewLogger("media")
	formatLog   = NewLogger("bridge")
	protocolLog = NewLogger("protocol")
)

type Logger struct {
	module  string
	account string
}

func NewLogger(module string) *Logger {
	return &Logger{module: module}
}

func (l *Logger) WithAccount(account string) *Logger {
	return &Logger{module: l.module, account: account}
}

func (l *Logger) Module(module string) *Logger {
	return &Logger{module: module, account: l.account}
}

func (l *Logger) Enabled(level LogLevel) bool {
	sink.mu.Lock()
	defer sink.mu.Unlock()
	return sink.enabled(l.module, level)
}

func (l *Logger) logf(level LogLevel, format string, v ...interface{}) {
	sink.log(level, l.module, l.account, fmt.Sprintf(format, v...))
}

func (l *Logger) Tracef(format string, v ...interface{}) {
	l.logf(LevelTrace, format, v...)
}

func (l *Logger) Debugf(format string, v ...interface{}) {
	l.logf(LevelDebug, format, v...)
}

func (l *Logger) Infof(format string, v ...interface{}) {
	l.logf(LevelInfo, format, v...)
}

func (l *Logger) Warnf(format string, v ...interface{}) {
	l.logf(LevelWarn, format, v...)
}

func (l *Logger) Errorf(format string, v ...interface{}) {
	l.logf(LevelError, format, v...)
}
