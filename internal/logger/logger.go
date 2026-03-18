package logger

import (
	"fmt"
	"log"
	"sort"
	"strings"
)

func Info(msg string, fields map[string]string) {
	log.Printf("[INFO] %s%s", msg, formatFields(fields))
}

func Error(msg string, err error, fields map[string]string) {
	if err != nil {
		log.Printf("[ERROR] %s: %v%s", msg, err, formatFields(fields))
		return
	}
	log.Printf("[ERROR] %s%s", msg, formatFields(fields))
}

func Fatal(msg string, err error, fields map[string]string) {
	if err != nil {
		log.Fatalf("[FATAL] %s: %v%s", msg, err, formatFields(fields))
		return
	}
	log.Fatalf("[FATAL] %s%s", msg, formatFields(fields))
}

func formatFields(fields map[string]string) string {
	if len(fields) == 0 {
		return ""
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, fields[k]))
	}
	return " " + strings.Join(parts, " ")
}
