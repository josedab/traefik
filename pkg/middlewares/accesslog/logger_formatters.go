package accesslog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// default format for time presentation.
const (
	commonLogTimeFormat = "02/Jan/2006:15:04:05 -0700"
	defaultValue        = "-"
)

// LogFormatter defines the interface for access log formatters.
type LogFormatter interface {
	Format(fields map[string]interface{}) ([]byte, error)
}

// CommonLogFormatter provides formatting in the Traefik common log format.
type CommonLogFormatter struct{}

// Format formats the log entry in the Traefik common log format.
func (f *CommonLogFormatter) Format(fields map[string]interface{}) ([]byte, error) {
	b := &bytes.Buffer{}

	timestamp := defaultValue
	if v, ok := fields[StartUTC]; ok {
		timestamp = v.(time.Time).Format(commonLogTimeFormat)
	} else if v, ok := fields[StartLocal]; ok {
		timestamp = v.(time.Time).Local().Format(commonLogTimeFormat)
	}

	var elapsedMillis int64
	if v, ok := fields[Duration]; ok {
		elapsedMillis = v.(time.Duration).Nanoseconds() / 1000000
	}

	_, err := fmt.Fprintf(b, "%s - %s [%s] \"%s %s %s\" %v %v %s %s %v %s %s %dms\n",
		toLog(fields, ClientHost, defaultValue, false),
		toLog(fields, ClientUsername, defaultValue, false),
		timestamp,
		toLog(fields, RequestMethod, defaultValue, false),
		toLog(fields, RequestPath, defaultValue, false),
		toLog(fields, RequestProtocol, defaultValue, false),
		toLog(fields, DownstreamStatus, defaultValue, true),
		toLog(fields, DownstreamContentSize, defaultValue, true),
		toLog(fields, "request_Referer", `"-"`, true),
		toLog(fields, "request_User-Agent", `"-"`, true),
		toLog(fields, RequestCount, defaultValue, true),
		toLog(fields, RouterName, `"-"`, true),
		toLog(fields, ServiceURL, `"-"`, true),
		elapsedMillis)

	return b.Bytes(), err
}

// GenericCLFLogFormatter provides formatting in the generic CLF log format.
type GenericCLFLogFormatter struct{}

// Format formats the log entry in the generic CLF log format.
func (f *GenericCLFLogFormatter) Format(fields map[string]interface{}) ([]byte, error) {
	b := &bytes.Buffer{}

	timestamp := defaultValue
	if v, ok := fields[StartUTC]; ok {
		timestamp = v.(time.Time).Format(commonLogTimeFormat)
	} else if v, ok := fields[StartLocal]; ok {
		timestamp = v.(time.Time).Local().Format(commonLogTimeFormat)
	}

	_, err := fmt.Fprintf(b, "%s - %s [%s] \"%s %s %s\" %v %v %s %s\n",
		toLog(fields, ClientHost, defaultValue, false),
		toLog(fields, ClientUsername, defaultValue, false),
		timestamp,
		toLog(fields, RequestMethod, defaultValue, false),
		toLog(fields, RequestPath, defaultValue, false),
		toLog(fields, RequestProtocol, defaultValue, false),
		toLog(fields, DownstreamStatus, defaultValue, true),
		toLog(fields, DownstreamContentSize, defaultValue, true),
		toLog(fields, "request_Referer", `"-"`, true),
		toLog(fields, "request_User-Agent", `"-"`, true))

	return b.Bytes(), err
}

// JSONLogFormatter provides formatting in JSON format.
type JSONLogFormatter struct{}

// Format formats the log entry in JSON format.
func (f *JSONLogFormatter) Format(fields map[string]interface{}) ([]byte, error) {
	// Create a copy to avoid modifying the original
	data := make(map[string]interface{}, len(fields))

	for k, v := range fields {
		// Convert time.Time and time.Duration to appropriate formats
		switch val := v.(type) {
		case time.Time:
			data[k] = val.Format(time.RFC3339)
		case time.Duration:
			data[k] = val.String()
		default:
			data[k] = v
		}
	}

	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	// Add newline
	return append(b, '\n'), nil
}

func toLog(fields map[string]interface{}, key, defaultValue string, quoted bool) interface{} {
	if v, ok := fields[key]; ok {
		if v == nil {
			return defaultValue
		}

		switch s := v.(type) {
		case string:
			return toLogEntry(s, defaultValue, quoted)

		case fmt.Stringer:
			return toLogEntry(s.String(), defaultValue, quoted)

		default:
			return v
		}
	}

	return defaultValue
}

func toLogEntry(s, defaultValue string, quote bool) string {
	if len(s) == 0 {
		return defaultValue
	}

	if quote {
		return `"` + s + `"`
	}
	return s
}
