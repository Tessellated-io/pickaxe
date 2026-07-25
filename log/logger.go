package log

import (
	"log/slog"
	"os"
	"strings"

	"github.com/dpotapov/slogpfx"
)

// Logger is a wrapper around a slog.logger, which keeps track of prefixes and raw keys,
// such that prefixese can be added in a hierarchical manner.
//
// Keys attached to the logger are deduplicated. Attaching a key that is already on the logger
// replaces the old value in place, rather than logging the key twice.
type Logger struct {
	*slog.Logger

	rawLogLevel string
	prefixes    []string

	// baseLogger has no attributes attached to it. Derived loggers are always built from it, so
	// that a repeated key can replace its previous value instead of being appended to it.
	baseLogger *slog.Logger
	attrs      []slog.Attr
}

// Default logger is simply at INFO level.
func Default() *Logger {
	return NewLogger("info")
}

// Create a new logger without a prefix
func NewLogger(rawLogLevel string) *Logger {
	return NewLoggerWithPrefixes(rawLogLevel, []string{})
}

// Create a new logger with a set of prefixes.
func NewLoggerWithPrefixes(rawLogLevel string, prefixes []string) *Logger {
	baseLogger := newLoggerWithLogLevel(rawLogLevel)
	return newLogger(baseLogger, rawLogLevel, prefixes, nil)
}

func newLogger(baseLogger *slog.Logger, rawLogLevel string, prefixes []string, attrs []slog.Attr) *Logger {
	// Set the prefix key to always be the prefix. It is merged like any other key, so that it is
	// replaced rather than repeated as prefixes and keys are added.
	prefix := strings.Join(prefixes, "")
	attrs = mergeAttrs(attrs, []slog.Attr{slog.String(prefixKey, prefix)})

	args := make([]any, len(attrs))
	for i, attr := range attrs {
		args[i] = attr
	}

	return &Logger{
		Logger:      baseLogger.With(args...),
		rawLogLevel: rawLogLevel,
		prefixes:    prefixes,

		baseLogger: baseLogger,
		attrs:      attrs,
	}
}

// Add an additional prefix to the logger
func (l *Logger) ApplyPrefix(prefix string) *Logger {
	prefixes := make([]string, 0, len(l.prefixes)+1)
	prefixes = append(prefixes, l.prefixes...)
	prefixes = append(prefixes, prefix)

	return newLogger(l.baseLogger, l.rawLogLevel, prefixes, l.attrs)
}

// Add a value to the logger. Keys already on the logger are replaced rather than repeated.
func (l *Logger) With(args ...any) *Logger {
	attrs := mergeAttrs(l.attrs, argsToAttrs(args))
	return newLogger(l.baseLogger, l.rawLogLevel, l.prefixes, attrs)
}

// mergeAttrs returns attrs with incoming applied on top of it. An incoming key that is already in
// attrs replaces the old value in place, keeping the position of the key's first appearance.
// Neither input is mutated.
func mergeAttrs(attrs, incoming []slog.Attr) []slog.Attr {
	merged := make([]slog.Attr, len(attrs), len(attrs)+len(incoming))
	copy(merged, attrs)

	indexes := make(map[string]int, len(merged)+len(incoming))
	for i, attr := range merged {
		indexes[attr.Key] = i
	}

	for _, attr := range incoming {
		if index, isDuplicate := indexes[attr.Key]; isDuplicate {
			merged[index] = attr
			continue
		}

		indexes[attr.Key] = len(merged)
		merged = append(merged, attr)
	}

	return merged
}

// badKey is the key slog assigns to a value it cannot pair with a key.
const badKey = "!BADKEY"

// argsToAttrs converts the loosely typed args that slog accepts - alternating keys and values, or
// slog.Attrs - into attributes, matching how slog itself interprets them.
func argsToAttrs(args []any) []slog.Attr {
	attrs := make([]slog.Attr, 0, len(args))

	for len(args) > 0 {
		switch arg := args[0].(type) {
		case string:
			// A trailing key with no value is a malformed pair.
			if len(args) == 1 {
				return append(attrs, slog.String(badKey, arg))
			}
			attrs = append(attrs, slog.Any(arg, args[1]))
			args = args[2:]
		case slog.Attr:
			attrs = append(attrs, arg)
			args = args[1:]
		default:
			// A value where a key was expected is a malformed pair.
			attrs = append(attrs, slog.Any(badKey, arg))
			args = args[1:]
		}
	}

	return attrs
}

// Prefix key is the "magic" key that makes this all work. Any value sent to this key is a prefix,
// with the intermediate handlers.
const prefixKey = "_prefixKey"

func newLoggerWithLogLevel(rawLogLevel string) *slog.Logger {
	// Get the default logging level
	loggingLevel := ParseLogLevel(rawLogLevel)
	lvl := new(slog.LevelVar)
	lvl.Set(loggingLevel)

	// This is the standard way to get slog to log to stdout
	textHandler := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: lvl,
	})

	// Custom prefix formatter. The default in slogpfx uses a '>' symbol.
	prefixFormatter := func(prefixes []slog.Value) string {
		p := make([]string, 0, len(prefixes))
		for _, prefix := range prefixes {
			if prefix.Any() == nil || prefix.String() == "" {
				continue // skip empty prefixes
			}
			p = append(p, prefix.String())
		}
		if len(p) == 0 {
			return ""
		}
		return strings.Join(p, "") + " "
	}

	// Handler that adds the prefix.
	prefixHandler := slogpfx.NewHandler(textHandler, &slogpfx.HandlerOptions{
		PrefixKeys:      []string{prefixKey},
		PrefixFormatter: prefixFormatter,
	})

	// Create a new slogger with the handler
	logger := slog.New(prefixHandler)

	return logger
}
