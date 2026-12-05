package model

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// Log is one line of the app's JSON log file. Times are tagged ts_type:"string" because wails can't
// resolve time.Time when generating TypeScript; it marshals to an RFC 3339 string.
type Log struct {
	Time    time.Time         `json:"time" ts_type:"string"`
	Fields  map[string]string `json:"fields,omitempty"`
	Error   string            `json:"error"`
	Level   string            `json:"level"`
	Message string            `json:"message"`
}

// LogFilter narrows a log query.
type LogFilter struct {
	// Limit caps how many of the newest lines are returned; zero uses the default.
	Limit int `json:"limit,omitempty"`

	TimeAfter  *time.Time `json:"timeAfter,omitempty" ts_type:"string"`
	TimeBefore *time.Time `json:"timeBefore,omitempty" ts_type:"string"`

	Level string `json:"level,omitempty"`
}

// UnmarshalJSON reads the known keys into Log's own fields and puts every other key into Fields.
func (l *Log) UnmarshalJSON(data []byte) error {
	type Alias Log

	alias := Alias{
		Fields: make(map[string]string),
	}

	if err := json.Unmarshal(data, &alias); err != nil {
		return fmt.Errorf("unmarshal log: %w", err)
	}

	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("unmarshal fields: %w", err)
	}

	for key, value := range fields {
		switch key {
		case "error", "level", "message", "time":
			continue
		default:
			switch v := value.(type) {
			case string:
				alias.Fields[key] = v
			case bool:
				alias.Fields[key] = strconv.FormatBool(v)
			case float64:
				alias.Fields[key] = strconv.FormatFloat(v, 'f', -1, 64)
			case nil:
				alias.Fields[key] = ""
			default:
				if b, err := json.Marshal(v); err == nil {
					alias.Fields[key] = string(b)
				} else {
					alias.Fields[key] = fmt.Sprintf("%v", v)
				}
			}
		}
	}

	*l = Log(alias)

	return nil
}
