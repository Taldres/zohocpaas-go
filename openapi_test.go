package zohocpaas

import (
	"encoding/json"
	"flag"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var openAPI = flag.String("zoho-openapi", "", "check the email contract against 'live' or a local Zoho OAS JSON file")

const openAPIURL = "https://www.zoho.com/sites/zweb/json/api/cpaas/oas.json"

// Only the schema features used by the email endpoint are relevant here.
type emailSchema struct {
	Ref                  string `json:"$ref"`
	Example              json.RawMessage
	Enum                 []json.RawMessage
	Type                 string
	Required             []string
	Properties           map[string]emailSchema
	Items                *emailSchema
	AdditionalProperties *emailSchema
}

type jsonContent struct {
	Required bool
	Content  map[string]struct{ Schema emailSchema }
}

type emailSpec struct {
	OpenAPI string
	Info    struct{ Version string }
	Servers []struct{ URL string }
	Paths   struct {
		Email struct {
			Servers []json.RawMessage
			Post    struct {
				Servers     []json.RawMessage
				OperationID string
				Deprecated  bool
				Security    []map[string][]string
				RequestBody jsonContent
				Responses   map[string]jsonContent
			}
		} `json:"/email"`
	}
	Components struct {
		Schemas         map[string]json.RawMessage
		SecuritySchemes map[string]struct{ Type, In, Name string }
	}
}

func TestZohoOpenAPI(t *testing.T) {
	if *openAPI == "" {
		t.Skip("pass -zoho-openapi=live or a file path for a manual check")
	}
	var src io.Reader
	if *openAPI == "live" {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, openAPIURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("download: %s", resp.Status)
		}
		src = resp.Body
	} else {
		file, err := os.Open(*openAPI)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = file.Close() }()
		src = file
	}
	var spec emailSpec
	if err := json.NewDecoder(io.LimitReader(src, 8<<20)).Decode(&spec); err != nil {
		t.Fatal(err)
	}
	t.Logf("OpenAPI %s, Zoho CPaaS %s", spec.OpenAPI, spec.Info.Version)
	if !strings.HasPrefix(spec.OpenAPI, "3.0.") {
		t.Fatalf("unsupported OpenAPI version %q", spec.OpenAPI)
	}
	const path = "/email"
	op := spec.Paths.Email.Post
	if op.Deprecated || op.OperationID != "send_email" {
		t.Fatal("expected an active POST /email operation named send_email")
	}
	if len(op.Servers) > 0 || len(spec.Paths.Email.Servers) > 0 {
		t.Fatal("review email server override")
	}
	if len(spec.Servers) == 0 || spec.Servers[0].URL+path != "https://cpaas.{dc}"+emailPath {
		t.Errorf("API server or version changed: %v", spec.Servers)
	}
	auth := spec.Components.SecuritySchemes["ApiKeyAuth"]
	if len(op.Security) != 1 || op.Security[0]["ApiKeyAuth"] == nil || auth.Type != "apiKey" || auth.In != "header" || auth.Name != "Authorization" {
		t.Error("review email authentication: expected ApiKeyAuth in the Authorization header")
	}
	if !op.RequestBody.Required {
		t.Error("POST /email request body is no longer required")
	}
	fields := map[string]string{}
	const media = "application/json"
	spec.collect(t, fields, "request", op.RequestBody.Content[media].Schema, 0)
	for status, response := range op.Responses {
		spec.collect(t, fields, status, response.Content[media].Schema, 0)
	}
	compareEmailContract(t, fields)
}

func (s *emailSpec) collect(t *testing.T, fields map[string]string, path string, schema emailSchema, depth int) {
	t.Helper()
	if depth > 24 {
		t.Fatalf("%s: cyclic or deeply nested schema", path)
	}
	if schema.Ref != "" {
		name, local := strings.CutPrefix(schema.Ref, "#/components/schemas/")
		ref, ok := s.Components.Schemas[name]
		if !local || !ok {
			t.Fatalf("%s: unsupported or missing reference %q", path, schema.Ref)
		}
		var resolved emailSchema
		if err := json.Unmarshal(ref, &resolved); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		s.collect(t, fields, path, resolved, depth+1)
		return
	}
	if schema.Type == "" {
		t.Fatalf("%s: missing JSON schema or unsupported type", path)
	}
	fields[path] = schema.Type
	schema.collectErrorCodes(fields, path)
	if len(schema.Required) > 0 {
		slices.Sort(schema.Required)
		fields[path] += " required=" + strings.Join(schema.Required, ",")
	}
	for name, prop := range schema.Properties {
		s.collect(t, fields, path+"."+name, prop, depth+1)
	}
	if schema.Items != nil {
		s.collect(t, fields, path+"[]", *schema.Items, depth+1)
	}
	if schema.AdditionalProperties != nil {
		s.collect(t, fields, path+".*", *schema.AdditionalProperties, depth+1)
	}
}

func (schema emailSchema) collectErrorCodes(fields map[string]string, path string) {
	status, _, _ := strings.Cut(path, ".")
	if (strings.HasPrefix(status, "4") || strings.HasPrefix(status, "5") || status == "default") &&
		(strings.HasSuffix(path, ".code") || strings.HasSuffix(path, ".error_code") || strings.HasSuffix(path, ".sub_code")) {
		if len(schema.Example) > 0 {
			fields[path+".example"] = string(schema.Example)
		}
		if len(schema.Enum) > 0 {
			values := make([]string, len(schema.Enum))
			for i, raw := range schema.Enum {
				values[i] = string(raw)
			}
			slices.Sort(values)
			fields[path+".enum"] = "[" + strings.Join(values, ",") + "]"
		}
	}
}

func emailContract(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile("testdata/openapi/email.txt")
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{}
	for line := range strings.Lines(string(data)) {
		path, kind, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || fields[path] != "" {
			t.Fatalf("invalid contract line %q", line)
		}
		fields[path] = kind
	}
	return fields
}

func compareEmailContract(t *testing.T, fields map[string]string) {
	t.Helper()
	want := emailContract(t)
	for _, path := range slices.Sorted(maps.Keys(want)) {
		if got, ok := fields[path]; !ok {
			t.Errorf("removed %s (%s)", path, want[path])
		} else if got != want[path] {
			t.Errorf("changed %s: %s -> %s", path, want[path], got)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(fields)) {
		if _, ok := want[path]; !ok {
			t.Errorf("added %s %s", path, fields[path])
		}
	}
}

// Check the SDK's wire format offline, including optional and nested fields.
func TestEmailOpenAPIContract(t *testing.T) {
	address := Address{Address: "sender@example.com", Name: "Sender"}
	body, err := json.Marshal(newEmailRequest(Email{
		From: address, To: []Address{address}, ReplyTo: []Address{address},
		Subject: "Subject", Text: "Text", HTML: "<p>Text</p>", Headers: map[string]string{"X-Test": "1"},
		ClientReference: "ref", IdempotencyKey: "key",
	}))
	if err != nil {
		t.Fatal(err)
	}
	var request map[string]any
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}
	// Zoho documents this field separately from the OpenAPI specification.
	delete(request, "idempotency_key")
	fields := emailContract(t)
	checkEmailValue(t, fields, "request", request)
	example := fields["400.data.error_code.example"]
	if !json.Valid([]byte(example)) {
		t.Fatalf("invalid error code example: %q", example)
	}
	response := newAPIError(http.StatusBadRequest, []byte(`{"data":{"error_code":`+example+`}}`))
	if response.Code != EmailCodeInvalidRequest {
		t.Errorf("email error example decoded as %q, want %q", response.Code, EmailCodeInvalidRequest)
	}
	for _, path := range []string{"201.request_id", "400.data.error_code", "400.data.message"} {
		if fields[path] != "string" {
			t.Errorf("review response decoding for %s", path)
		}
	}
}

func checkEmailValue(t *testing.T, fields map[string]string, path string, value any) {
	t.Helper()
	kind, required, _ := strings.Cut(fields[path], " required=")
	switch v := value.(type) {
	case map[string]any:
		if kind != "object" {
			break
		}
		if required != "" {
			for name := range strings.SplitSeq(required, ",") {
				if _, ok := v[name]; !ok {
					t.Errorf("missing required field %s.%s", path, name)
				}
			}
		}
		for name, item := range v {
			if fields[path+".*"] != "" {
				name = "*"
			}
			checkEmailValue(t, fields, path+"."+name, item)
		}
		return
	case []any:
		if kind != "array" {
			break
		}
		for _, item := range v {
			checkEmailValue(t, fields, path+"[]", item)
		}
		return
	case string:
		if kind == "string" {
			return
		}
	}
	t.Errorf("%s: SDK sent %T, expected schema type %q", path, value, kind)
}

func TestOpenAPIEmailErrorCodeMetadata(t *testing.T) {
	var schema emailSchema
	if err := json.Unmarshal([]byte(`{
 "type":"object","properties":{
 "code":{"type":"string","example":"TM_4001","enum":["TM_4001","TM_3004"]},
 "details":{"type":"array","items":{"type":"object","properties":{
 "code":{"type":"string","example":"SERR_157","enum":["SERR_157","SM_111"]}}}}
 }}`), &schema); err != nil {
		t.Fatal(err)
	}
	var spec emailSpec
	fields := map[string]string{}
	spec.collect(t, fields, "400", schema, 0)
	spec.collect(t, fields, "201", schema, 0)
	for path, want := range map[string]string{
		"400.code.example":           `"TM_4001"`,
		"400.code.enum":              `["TM_3004","TM_4001"]`,
		"400.details[].code.example": `"SERR_157"`,
		"400.details[].code.enum":    `["SERR_157","SM_111"]`,
		"201.code.example":           "",
		"201.code.enum":              "",
	} {
		if got := fields[path]; got != want {
			t.Errorf("%s = %s, want %s", path, got, want)
		}
	}
}
