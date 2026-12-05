package codegen

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCollectFileModel_MediaContentValidationErrors(t *testing.T) {
	tests := []struct {
		name      string
		proto     string
		wantError string
	}{
		{
			name: "non-bytes scalar field",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  string image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
			wantError: "requires a bytes or repeated bytes field",
		},
		{
			name: "map field",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  map<string, bytes> images = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
			wantError: "requires a bytes or repeated bytes field",
		},
		{
			name: "nested message field",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message Inner { bytes data = 1; }
message GetResponse {
  Inner image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
			wantError: "requires a bytes or repeated bytes field",
		},
		{
			name: "request field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}
message GetResponse {}`,
			wantError: "not allowed on request fields",
		},
		{
			name: "nested response field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message Page {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}
message GetResponse { Page page = 1; }`,
			wantError: "only allowed on top-level fields of a tool response message",
		},
		{
			name: "prompt message field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
message BadPrompt {
  option (mcp.options.v1.prompt) = { name: "bad" };
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
			wantError: "only allowed on top-level fields of a tool response message",
		},
		{
			name: "resource message field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
message BadResource {
  option (mcp.options.v1.resource) = { uri: "res://bad" };
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
			wantError: "only allowed on top-level fields of a tool response message",
		},
		{
			name: "content inside real oneof rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  oneof payload {
    bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
    string text = 2;
  }
}`,
			wantError: "is not allowed inside a oneof",
		},
		{
			name: "mime_type_field inside real oneof rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type_field: "mime_type" }];
  oneof format {
    string mime_type = 2;
    int32 code = 3;
  }
}`,
			wantError: "must not be inside a oneof",
		},
		{
			name: "CONTENT_KIND_NONE rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_NONE, mime_type: "image/png" }];
}`,
			wantError: "CONTENT_KIND_IMAGE or CONTENT_KIND_AUDIO",
		},
		{
			name: "both mime_type and mime_type_field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png", mime_type_field: "mime_type" }];
  string mime_type = 2;
}`,
			wantError: "mutually exclusive",
		},
		{
			name: "neither mime_type nor mime_type_field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE }];
}`,
			wantError: "requires either mime_type or mime_type_field",
		},
		{
			name: "malformed static mime_type rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "not-a-mime" }];
}`,
			wantError: "invalid content mime_type",
		},
		{
			name: "nonexistent mime_type_field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type_field: "missing_field" }];
}`,
			wantError: "does not exist on message",
		},
		{
			name: "non-string mime_type_field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type_field: "mime_code" }];
  int32 mime_code = 2;
}`,
			wantError: "must be a singular string field",
		},
		{
			name: "repeated string mime_type_field rejected",
			proto: `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service BadAPI { rpc Get(GetRequest) returns (GetResponse); }
message GetRequest {}
message GetResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type_field: "mime_types" }];
  repeated string mime_types = 2;
}`,
			wantError: "must be a singular string field",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			plugin := newTempProtogenPlugin(t, map[string]string{
				"test/v1/bad.proto": tc.proto,
			}, "test/v1/bad.proto")
			err := Generate(plugin, Options{Language: LanguageGo})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("Generate error = %v, want substring %q", err, tc.wantError)
			}
		})
	}
}

func TestValidateServer_InstructionsErrors(t *testing.T) {
	tests := []struct {
		name      string
		serverOpt string
		wantError string
	}{
		{
			name:      "both instructions and instructions_file",
			serverOpt: `name: "s" instructions: "inline" instructions_file: "docs/instructions.md"`,
			wantError: "mutually exclusive",
		},
		{
			name:      "absolute instructions_file",
			serverOpt: `name: "s" instructions_file: "/etc/passwd"`,
			wantError: "instructions_file",
		},
		{
			name:      "parent traversal instructions_file",
			serverOpt: `name: "s" instructions_file: "../secret.md"`,
			wantError: "instructions_file",
		},
		{
			name:      "whitespace instructions_file",
			serverOpt: `name: "s" instructions_file: "   "`,
			wantError: "instructions_file",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			plugin := newTempProtogenPlugin(t, map[string]string{
				"test/v1/srv.proto": `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
option (mcp.options.v1.server) = { ` + tc.serverOpt + ` };
service SrvAPI { rpc Ping(PingRequest) returns (PingResponse); }
message PingRequest {}
message PingResponse {}`,
			}, "test/v1/srv.proto")
			err := Generate(plugin, Options{Language: LanguageGo})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("Generate error = %v, want substring %q", err, tc.wantError)
			}
		})
	}
}

func TestSchema_IntegerValueAndComplexDefaults(t *testing.T) {
	plugin := newTempProtogenPlugin(t, map[string]string{
		"test/v1/schema_edge.proto": `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
import "google/protobuf/struct.proto";

service EdgeAPI { rpc Check(CheckRequest) returns (CheckResponse); }

enum Mode {
  MODE_NONE = 0 [(mcp.options.v1.enum_value) = { hidden: true }];
  MODE_FAST = 1;
  MODE_SAFE = 2;
}

message CheckRequest {
  repeated int32 nums = 1 [(mcp.options.v1.field) = {
    default_value: { array_value: { items: [{ integer_value: 1 }, { integer_value: 42 }] } }
  }];
  map<string, google.protobuf.Value> meta = 2 [(mcp.options.v1.field) = {
    default_value: { object_value: { properties: [{ key: "big" value: { integer_value: 9007199254740993 } }] } }
    examples: [{ object_value: { properties: [{ key: "neg" value: { integer_value: -9007199254740993 } }] } }]
  }];
  optional Mode mode = 3 [(mcp.options.v1.field) = {
    default_value: { string_value: "MODE_FAST" }
  }];
}

message CheckResponse {}`,
	}, "test/v1/schema_edge.proto")

	file := plugin.FilesByPath["test/v1/schema_edge.proto"]
	model, err := CollectFileModel(file, Options{Language: LanguageGo})
	if err != nil {
		t.Fatalf("CollectFileModel: %v", err)
	}
	raw := model.Services[0].Methods[0].InputSchemaJSON
	if !strings.Contains(raw, "9007199254740993") || !strings.Contains(raw, "-9007199254740993") {
		t.Fatalf("input schema lost 64-bit integer precision: %s", raw)
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("decode schema: %v", err)
	}
	props := doc["properties"].(map[string]any)
	nums := props["nums"].(map[string]any)
	numsDef, ok := nums["default"].([]any)
	if !ok || len(numsDef) != 2 || numsDef[1].(json.Number).String() != "42" {
		t.Fatalf("nums.default = %#v, want [1 42]", nums["default"])
	}
	meta := props["meta"].(map[string]any)
	metaDef := meta["default"].(map[string]any)
	if metaDef["big"].(json.Number).String() != "9007199254740993" {
		t.Fatalf("meta.default.big = %#v, want 9007199254740993", metaDef["big"])
	}
	metaEx := meta["examples"].([]any)[0].(map[string]any)
	if metaEx["neg"].(json.Number).String() != "-9007199254740993" {
		t.Fatalf("meta.examples[0].neg = %#v, want -9007199254740993", metaEx["neg"])
	}
	mode := props["mode"].(map[string]any)
	if mode["default"] != "MODE_FAST" {
		t.Fatalf("optional enum mode.default = %#v, want MODE_FAST", mode["default"])
	}
}

func TestCollectFileModel_MediaMultiFileOptionalAndHidden(t *testing.T) {
	t.Run("multi-file messages.proto and service.proto", func(t *testing.T) {
		plugin := newTempProtogenPlugin(t, map[string]string{
			"test/v1/messages.proto": `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
message GetScanRequest { string id = 1; }
message GetScanResponse {
  string id = 1;
  optional bytes image = 2 [(mcp.options.v1.field).content = {
    kind: CONTENT_KIND_IMAGE
    mime_type_field: "mime_type"
  }];
  optional string mime_type = 3;
}`,
			"test/v1/service.proto": `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "test/v1/messages.proto";
service ScanAPI {
  rpc GetScan(GetScanRequest) returns (GetScanResponse);
}`,
		}, "test/v1/messages.proto", "test/v1/service.proto")

		if err := Generate(plugin, Options{Language: LanguageGo}); err != nil {
			t.Fatalf("Generate multi-file: %v", err)
		}

		svcModel, err := CollectFileModel(plugin.FilesByPath["test/v1/service.proto"], Options{Language: LanguageGo})
		if err != nil {
			t.Fatalf("CollectFileModel(service.proto): %v", err)
		}
		method := svcModel.Services[0].Methods[0]
		if len(method.MediaFields) != 1 || method.MediaFields[0].ProtoName != "image" || method.MediaFields[0].MIMETypeField != "mime_type" {
			t.Fatalf("imported response MediaFields = %+v, want [image/mime_type]", method.MediaFields)
		}
		if strings.Contains(method.OutputSchemaJSON, `"image"`) {
			t.Fatalf("imported response outputSchema must omit image: %s", method.OutputSchemaJSON)
		}
	})

	t.Run("hidden RPC response with content succeeds", func(t *testing.T) {
		plugin := newTempProtogenPlugin(t, map[string]string{
			"test/v1/hidden.proto": `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
service HiddenAPI {
  rpc SecretScan(SecretScanRequest) returns (SecretScanResponse) {
    option (mcp.options.v1.method) = { hidden: true };
  }
}
message SecretScanRequest {}
message SecretScanResponse {
  bytes image = 1 [(mcp.options.v1.field).content = { kind: CONTENT_KIND_IMAGE, mime_type: "image/png" }];
}`,
		}, "test/v1/hidden.proto")
		if err := Generate(plugin, Options{Language: LanguageGo}); err != nil {
			t.Fatalf("Generate hidden RPC: %v", err)
		}
	})
}

func TestGencodeVersionSelectionAcrossTargets(t *testing.T) {
	serviceOnlyProto := `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
service CompatAPI { rpc Ping(PingRequest) returns (PingResponse); }
message PingRequest {}
message PingResponse { string ok = 1; }`

	factoryV11Proto := `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
option (mcp.options.v1.server) = { name: "compat" version: "v1.0.0" };
service CompatAPI { rpc Ping(PingRequest) returns (PingResponse); }
message PingRequest {}
message PingResponse { string ok = 1; }`

	v12Proto := `syntax = "proto3";
package test.v1;
option go_package = "example.com/test/v1;testv1";
import "mcp/options/v1/options.proto";
option (mcp.options.v1.server) = { name: "modern" title: "Modern Server" version: "v1.2.0" };
service ModernAPI { rpc Ping(PingRequest) returns (PingResponse); }
message PingRequest {}
message PingResponse { string ok = 1; }`

	checks := []struct {
		lang        Language
		serviceOnly string
		factoryV11  string
		v12         string
		file        string
	}{
		{LanguagePython, "check_gencode_version(1)", "check_gencode_version(1)", "check_gencode_version(2)", "test/v1/svc_mcp.py"},
		{LanguageTypeScript, "checkGencodeVersion(1)", "checkGencodeVersion(2)", "checkGencodeVersion(2)", "test/v1/svc_mcp.ts"},
		{LanguageJava, "checkGencodeVersion(1)", "checkGencodeVersion(1)", "checkGencodeVersion(2)", "test/v1/SvcMcp.java"},
		{LanguageKotlin, "checkGencodeVersion(1)", "checkGencodeVersion(1)", "checkGencodeVersion(2)", "test/v1/svc_mcp.kt"},
		{LanguageSwift, "checkGencodeVersion(1)", "checkGencodeVersion(2)", "checkGencodeVersion(2)", "test/v1/svc.mcp.swift"},
	}

	for _, c := range checks {
		t.Run(string(c.lang), func(t *testing.T) {
			pSvc := newTempProtogenPlugin(t, map[string]string{"test/v1/svc.proto": serviceOnlyProto}, "test/v1/svc.proto")
			if err := Generate(pSvc, Options{Language: c.lang}); err != nil {
				t.Fatalf("Generate service-only (%s): %v", c.lang, err)
			}
			if out := string(generatedFileContent(t, pSvc, c.file)); !strings.Contains(out, c.serviceOnly) {
				t.Fatalf("%s service-only output missing %q", c.lang, c.serviceOnly)
			}

			pFactory := newTempProtogenPlugin(t, map[string]string{"test/v1/svc.proto": factoryV11Proto}, "test/v1/svc.proto")
			if err := Generate(pFactory, Options{Language: c.lang}); err != nil {
				t.Fatalf("Generate factory-v11 (%s): %v", c.lang, err)
			}
			if out := string(generatedFileContent(t, pFactory, c.file)); !strings.Contains(out, c.factoryV11) {
				t.Fatalf("%s factory-v11 output missing %q", c.lang, c.factoryV11)
			}

			p12 := newTempProtogenPlugin(t, map[string]string{"test/v1/svc.proto": v12Proto}, "test/v1/svc.proto")
			if err := Generate(p12, Options{Language: c.lang}); err != nil {
				t.Fatalf("Generate v1.2 (%s): %v", c.lang, err)
			}
			if out := string(generatedFileContent(t, p12, c.file)); !strings.Contains(out, c.v12) {
				t.Fatalf("%s v1.2 output missing %q", c.lang, c.v12)
			}
		})
	}
}
