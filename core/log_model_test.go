package core_test

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tests"
	"github.com/pocketbase/pocketbase/tools/types"
)

func TestLogTableName(t *testing.T) {
	t.Parallel()

	var log core.Log

	if name := log.TableName(); name != core.LogsTableName {
		t.Fatalf("Expected Log table name %q, got %q", core.LogsTableName, name)
	}
}

func TestLogDBExport(t *testing.T) {
	t.Parallel()

	testApp, _ := tests.NewTestApp()
	defer testApp.Cleanup()

	date, err := types.ParseDateTime("2026-08-18 10:20:30.456Z")
	if err != nil {
		t.Fatal(err)
	}

	messageLimit := 8000
	dataLimit := 16 << 10

	scenarios := []struct {
		name       string
		log        core.Log
		limit      int64 // 0 -> use default
		expectJSON string
	}{
		{
			"empty log",
			core.Log{},
			0,
			`{"created":"","data":{},"id":"","level":0,"message":""}`,
		},
		{
			"with message and data below the default limits",
			core.Log{
				BaseModel: core.BaseModel{Id: "test_id"},
				Created:   date,
				Level:     123,
				Message:   "test_message",
				Data:      types.JSONMap[any]{"a": "test1", "b": "test2"},
			},
			0,
			`{"created":"2026-08-18 10:20:30.456Z","data":{"a":"test1","b":"test2"},"id":"test_id","level":123,"message":"test_message"}`,
		},
		{
			"with message and data exactly the default limits",
			core.Log{
				BaseModel: core.BaseModel{Id: "test_id"},
				Created:   date,
				Level:     123,
				Message:   strings.Repeat("a", messageLimit),
				Data:      types.JSONMap[any]{"a": "test1", "b": "test2", "c": strings.Repeat("a", dataLimit-32)},
			},
			0,
			`{"created":"2026-08-18 10:20:30.456Z","data":{"a":"test1","b":"test2","c":"` + strings.Repeat("a", dataLimit-32) + `"},"id":"test_id","level":123,"message":"` + strings.Repeat("a", messageLimit) + `"}`,
		},
		{
			"with message and data above the default limits",
			core.Log{
				BaseModel: core.BaseModel{Id: "test_id"},
				Created:   date,
				Level:     123,
				Message:   strings.Repeat("a", messageLimit) + "x",                                                      // "x" should be omitted
				Data:      types.JSONMap[any]{"a": "test1", "b": "test2", "c": strings.Repeat("a", dataLimit-32) + "x"}, // the end will be incomplete and something like `"c":"...aaaaaax`
			},
			0,
			`{"created":"2026-08-18 10:20:30.456Z","data":{"__pb_truncated__":true,"a":"test1","b":"test2","c":"` + strings.Repeat("a", dataLimit-32) + `x"},"id":"test_id","level":123,"message":"` + strings.Repeat("a", messageLimit) + `"}`,
		},
		{
			"with data above custom limit",
			core.Log{
				BaseModel: core.BaseModel{Id: "test_id"},
				Created:   date,
				Level:     123,
				Message:   "test_message",
				Data:      types.JSONMap[any]{"a": "test1", "b": "test2", "c": strings.Repeat("a", (2<<10)-32) + "x"}, // the end will be incomplete and something like `"c":"...aaaaaax`
			},
			2 << 10,
			`{"created":"2026-08-18 10:20:30.456Z","data":{"__pb_truncated__":true,"a":"test1","b":"test2","c":"` + strings.Repeat("a", (2<<10)-32) + `x"},"id":"test_id","level":123,"message":"test_message"}`,
		},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			testApp.Settings().Logs.MaxDataSize = s.limit

			result, err := s.log.DBExport(testApp)
			if err != nil {
				t.Fatal(err)
			}

			raw, err := json.Marshal(result, json.Deterministic(true))
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(raw, []byte(s.expectJSON)) {
				t.Fatalf("Expected export data\n%s\ngot\n%s", s.expectJSON, raw)
			}
		})
	}
}

// invalidUTF8Surrogate is the raw bytes of percent-decoded %ED%A0%80 (U+D800).
// Request log messages store this when a URL contains that sequence.
var invalidUTF8Surrogate = string([]byte{0xed, 0xa0, 0x80})

func TestLogDBExportInvalidUTF8(t *testing.T) {
	t.Parallel()

	testApp, _ := tests.NewTestApp()
	defer testApp.Cleanup()

	date, err := types.ParseDateTime("2026-08-18 10:20:30.456Z")
	if err != nil {
		t.Fatal(err)
	}

	// truncation at 8000 bytes can split a multi-byte sequence
	truncatedInvalid := strings.Repeat("a", 7999) + "é" // 'é' is 2 bytes (c3 a9); cut leaves trailing 0xc3

	scenarios := []struct {
		name    string
		message string
	}{
		{
			"surrogate bytes from percent-decoded URL",
			"GET /api/health?x=" + invalidUTF8Surrogate,
		},
		{
			"incomplete UTF-8 sequence",
			"hello" + string([]byte{0xc3}),
		},
		{
			"invalid byte in the middle",
			"start" + string([]byte{0xff}) + "end",
		},
		{
			"message truncated mid-codepoint",
			truncatedInvalid,
		},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			log := core.Log{
				BaseModel: core.BaseModel{Id: "test_id"},
				Created:   date,
				Message:   s.message,
				Data:      types.JSONMap[any]{"status": 200},
			}

			result, err := log.DBExport(testApp)
			if err != nil {
				t.Fatal(err)
			}

			msg, ok := result["message"].(string)
			if !ok {
				t.Fatalf("expected string message, got %T", result["message"])
			}
			if !utf8.ValidString(msg) {
				t.Fatalf("exported message must be valid UTF-8, got %q", msg)
			}

			raw, err := json.Marshal(result, json.Deterministic(true))
			if err != nil {
				t.Fatalf("exported log must be JSON-encodable, got %v", err)
			}

			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("exported JSON must parse, got %v body %s", err, raw)
			}
		})
	}
}

func TestLogJSONEncodingInvalidUTF8(t *testing.T) {
	t.Parallel()

	date, err := types.ParseDateTime("2026-08-18 10:20:30.456Z")
	if err != nil {
		t.Fatal(err)
	}

	validLog := &core.Log{
		BaseModel: core.BaseModel{Id: "valid_log"},
		Created:   date,
		Message:   "GET /api/health",
		Data:      types.JSONMap[any]{"status": 200},
	}

	scenarios := []struct {
		name string
		log  core.Log
	}{
		{
			"invalid UTF-8 in message (request line)",
			core.Log{
				BaseModel: core.BaseModel{Id: "bad_message"},
				Created:   date,
				Level:     0,
				Message:   "GET /api/health?x=" + invalidUTF8Surrogate,
				Data:      types.JSONMap[any]{"status": 200, "type": "request", "url": "/api/health?x=%ED%A0%80"},
			},
		},
		{
			"incomplete UTF-8 sequence in message",
			core.Log{
				BaseModel: core.BaseModel{Id: "bad_incomplete"},
				Created:   date,
				Message:   "hello" + string([]byte{0xc3}),
				Data:      types.JSONMap[any]{"status": 200},
			},
		},
		{
			"invalid UTF-8 in data string",
			core.Log{
				BaseModel: core.BaseModel{Id: "bad_data"},
				Created:   date,
				Message:   "ok",
				Data:      types.JSONMap[any]{"url": "/api/health?x=" + invalidUTF8Surrogate},
			},
		},
	}

	for _, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := json.MarshalWrite(&buf, s.log); err != nil {
				t.Fatalf("MarshalWrite returned %v after writing truncated body %q", err, buf.String())
			}

			raw := buf.Bytes()
			if !utf8.Valid(raw) {
				t.Fatalf("JSON body is not valid UTF-8: %q", raw)
			}

			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("JSON body must parse, got %v body %q", err, raw)
			}

			if parsed["id"] != s.log.Id {
				t.Fatalf("expected id %q, got %#v", s.log.Id, parsed["id"])
			}
			if _, ok := parsed["level"]; !ok {
				t.Fatalf("truncated JSON missing level: %s", raw)
			}

			msg, _ := parsed["message"].(string)
			if !utf8.ValidString(msg) {
				t.Fatalf("message is not valid UTF-8: %q", msg)
			}
		})
	}

	t.Run("list payload with mixed valid and invalid messages", func(t *testing.T) {
		payload := map[string]any{
			"items": []*core.Log{
				validLog,
				{
					BaseModel: core.BaseModel{Id: "bad_message"},
					Created:   date,
					Message:   "GET /api/health?x=" + invalidUTF8Surrogate,
					Data:      types.JSONMap[any]{"status": 200},
				},
				{
					BaseModel: core.BaseModel{Id: "valid_log_2"},
					Created:   date,
					Message:   "GET /api/health",
					Data:      types.JSONMap[any]{"status": 200},
				},
			},
			"page":       1,
			"perPage":    30,
			"totalItems": 3,
			"totalPages": 1,
		}

		var buf bytes.Buffer
		if err := json.MarshalWrite(&buf, payload); err != nil {
			t.Fatalf("list MarshalWrite returned %v after writing truncated body %q", err, buf.String())
		}

		raw, err := io.ReadAll(&buf)
		if err != nil {
			t.Fatal(err)
		}

		var parsed struct {
			Items      []map[string]any `json:"items"`
			TotalItems int              `json:"totalItems"`
			Page       int              `json:"page"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("list JSON must parse, got %v body %q", err, raw)
		}
		if parsed.TotalItems != 3 || parsed.Page != 1 || len(parsed.Items) != 3 {
			t.Fatalf("list JSON lost items after invalid UTF-8: %+v body %s", parsed, raw)
		}
	})
}
