package core

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/tools/types"
)

var (
	_ Model      = (*Log)(nil)
	_ DBExporter = (*Log)(nil)
)

const LogsTableName = "_logs"

const (
	defaultMaxLogDataSize    = 16 << 10 // ~16kb
	defaultMaxLogMessageSize = 8000
)

type Log struct {
	BaseModel

	Created types.DateTime     `db:"created" json:"created"`
	Data    types.JSONMap[any] `db:"data" json:"data"`
	Message string             `db:"message" json:"message"`
	Level   int                `db:"level" json:"level"`
}

func (l *Log) TableName() string {
	return LogsTableName
}

// DBExport prepares and exports the current log model for db persistence.
//
// It also truncates the log's message and data to ensure that it is
// under app.Settings().Logs.MaxDataSize.
func (l *Log) DBExport(app App) (map[string]any, error) {
	result := map[string]any{
		"id":      l.Id,
		"created": l.Created,
		"level":   l.Level,
	}

	// truncate the raw message bytes, then replace any invalid UTF-8
	// (truncation may split a multi-byte sequence; request lines may
	// contain percent-decoded invalid UTF-8 such as U+D800)
	msg := l.Message
	if int64(len(msg)) > defaultMaxLogMessageSize {
		msg = msg[:defaultMaxLogMessageSize]
	}
	if !utf8.ValidString(msg) {
		msg = strings.ToValidUTF8(msg, string(utf8.RuneError))
	}
	result["message"] = msg

	if len(l.Data) == 0 {
		result["data"] = l.Data
	} else {
		maxDataSize := app.Settings().Logs.MaxDataSize
		if maxDataSize == 0 {
			maxDataSize = defaultMaxLogDataSize
		}

		rawData, err := l.Data.MarshalJSON()
		if err != nil {
			return nil, err
		}

		if int64(len(rawData)) > maxDataSize {
			truncatedData := types.JSONMap[any]{}

			// ignore syntax errors in case of truncated incomplete json
			//
			// jsonv2 stream decodes and all "valid" attrs read up to the
			// invalid part will be populated in truncatedData
			_ = json.Unmarshal(rawData[:maxDataSize], &truncatedData)

			truncatedData["__pb_truncated__"] = true

			rawData, err = truncatedData.MarshalJSON()
			if err != nil {
				return nil, err
			}
		}

		result["data"] = types.JSONRaw(rawData)
	}

	return result, nil
}

// MarshalJSON implements the [json.Marshaler] interface.
//
// Invalid UTF-8 in Message or Data is replaced with U+FFFD so that
// encoding/json/v2 cannot fail mid-stream after an HTTP 200 has already
// been written (see GET /api/logs).
func (l Log) MarshalJSON() ([]byte, error) {
	type alias struct {
		Id      string         `json:"id"`
		Created types.DateTime `json:"created"`
		Data    map[string]any `json:"data"`
		Message string         `json:"message"`
		Level   int            `json:"level"`
	}

	data := map[string]any(l.Data)
	if data == nil {
		data = map[string]any{}
	}

	return json.Marshal(alias{
		Id:      l.Id,
		Created: l.Created,
		Data:    data,
		Message: l.Message,
		Level:   l.Level,
	}, json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
}
