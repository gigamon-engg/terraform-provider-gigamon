package commonresources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"terraform-provider-gigamon/internal/fmclient"
)

func TestExtractAWSCredentialID(t *testing.T) {
	tests := []struct {
		name     string
		payload  string
		expected string
	}{
		{
			name:     "top-level id",
			payload:  `{"id":"cred-1"}`,
			expected: "cred-1",
		},
		{
			name:     "nested awsCredential id",
			payload:  `{"awsCredential":{"id":"cred-2"}}`,
			expected: "cred-2",
		},
		{
			name:     "single list element id",
			payload:  `{"awsCredentials":[{"id":"cred-3"}]}`,
			expected: "cred-3",
		},
		{
			name:     "no id present",
			payload:  `{"status":"ok"}`,
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractAWSCredentialID([]byte(tt.payload))
			if got != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestNormalizeAWSCredentialID(t *testing.T) {
	raw, err := normalizeAWSCredentialID("awsCredential::aws::abc-123")
	if err != nil {
		t.Fatalf("unexpected error for typed id: %v", err)
	}
	if raw != "abc-123" {
		t.Fatalf("expected abc-123, got %q", raw)
	}

	raw, err = normalizeAWSCredentialID("raw-id")
	if err != nil {
		t.Fatalf("unexpected error for raw id: %v", err)
	}
	if raw != "raw-id" {
		t.Fatalf("expected raw-id, got %q", raw)
	}
}

func TestSetAWSCredentialStateSecretIsNotPersisted(t *testing.T) {
	data := &AWSCredentialModel{}

	err := setAWSCredentialState(data, fmAWSCredential{
		ID:              "xyz-123",
		Name:            "Mustaq",
		CredentialState: "validated",
		AccessKey:       "AKIAEXAMPLE",
		AuthType:        "basicCredentials",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.ID.ValueString() != "awsCredential::aws::xyz-123" {
		t.Fatalf("unexpected typed id: %q", data.ID.ValueString())
	}
	if !data.SecretKey.IsNull() {
		t.Fatalf("expected secret_key to be null in state")
	}
	if data.Name.ValueString() != "Mustaq" {
		t.Fatalf("unexpected name: %q", data.Name.ValueString())
	}
}

func TestValidateUniqueCredentialNameAgainstMatches(t *testing.T) {
	tests := []struct {
		name        string
		credential   string
		currentRawID string
		matching     []fmAWSCredential
		wantErr      string
	}{
		{
			name:        "create with unique name",
			credential:   "cred-a",
			currentRawID: "",
			matching:     nil,
			wantErr:      "",
		},
		{
			name:        "create with duplicate name",
			credential:   "cred-a",
			currentRawID: "",
			matching:     []fmAWSCredential{{ID: "1", Name: "cred-a"}},
			wantErr:      "credential name {cred-a} exists",
		},
		{
			name:        "update same credential only",
			credential:   "cred-a",
			currentRawID: "1",
			matching:     []fmAWSCredential{{ID: "1", Name: "cred-a"}},
			wantErr:      "",
		},
		{
			name:        "update collides with another credential",
			credential:   "cred-a",
			currentRawID: "1",
			matching:     []fmAWSCredential{{ID: "1", Name: "cred-a"}, {ID: "2", Name: "cred-a"}},
			wantErr:      "credential name {cred-a} exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateUniqueAWSCredentialNameAgainstMatches(tt.credential, tt.currentRawID, tt.matching)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("expected error %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestFindCredentialsByNameMatchesCaseInsensitive(t *testing.T) {
	credentials := []fmAWSCredential{
		{ID: "1", Name: "ProdCred"},
		{ID: "2", Name: "prodcred"},
		{ID: "3", Name: "Other"},
	}

	matching := findAWSCredentialsByName(credentials, "prodcred")
	if len(matching) != 2 {
		t.Fatalf("expected 2 matching credentials, got %d", len(matching))
	}
}

func TestValidateAWSCredentialConfigRejectsWhitespaceOnlyFields(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*AWSCredentialModel)
		wantErr string
	}{
		{
			name: "whitespace name",
			mutate: func(data *AWSCredentialModel) {
				data.Name = types.StringValue("   ")
			},
			wantErr: "name must be provided and contain non-whitespace characters",
		},
		{
			name: "whitespace access key",
			mutate: func(data *AWSCredentialModel) {
				data.AccessKey = types.StringValue("\t  ")
			},
			wantErr: "access_key must be provided and contain non-whitespace characters",
		},
		{
			name: "whitespace secret key",
			mutate: func(data *AWSCredentialModel) {
				data.SecretKey = types.StringValue("  \n ")
			},
			wantErr: "secret_key must be provided and contain non-whitespace characters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := validAWSCredentialTestModel()
			tt.mutate(&data)

			err := validateAWSCredentialConfig(data, false)
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if err.Error() != tt.wantErr {
				t.Fatalf("expected error %q, got %q", tt.wantErr, err.Error())
			}
		})
	}
}

func TestValidateAWSCredentialConfigAllowsUnknownsDuringConfigValidation(t *testing.T) {
	data := validAWSCredentialTestModel()
	data.SecretKey = types.StringUnknown()

	if err := validateAWSCredentialConfig(data, true); err != nil {
		t.Fatalf("expected unknown write-only secret_key to be allowed during config validation: %v", err)
	}
}

func validAWSCredentialTestModel() AWSCredentialModel {
	return AWSCredentialModel{
		Name:      types.StringValue("cred-a"),
		AccessKey: types.StringValue("AKIAEXAMPLE"),
		SecretKey: types.StringValue("secret-value"),
	}
}

func TestParseAWSCredentialByIDResponse(t *testing.T) {
	got, err := parseAWSCredentialByIDResponse("id-1", []byte(`{"awsCredential":{"id":"id-1","name":"c"}}`))
	if err != nil || got.ID != "id-1" {
		t.Fatalf("valid response: got %+v, err %v", got, err)
	}

	for _, body := range []string{`{}`, `{ }`, `{"awsCredential":{}}`} {
		_, err := parseAWSCredentialByIDResponse("id-1", []byte(body))
		if !errors.Is(err, errAWSCredentialEmptyResponse) {
			t.Fatalf("body %q: expected empty-response error, got %v", body, err)
		}
		if !strings.Contains(err.Error(), "id-1") {
			t.Fatalf("body %q: error should identify the credential id: %v", body, err)
		}
	}

	if _, err := parseAWSCredentialByIDResponse("id-1", []byte(`not json`)); err == nil {
		t.Fatal("expected parse error for invalid JSON")
	}
}

func TestSetAWSCredentialStatePreservesMaskedOrOmittedFields(t *testing.T) {
	for _, accessKey := range []string{"", "AKIA****MPLE"} {
		data := validAWSCredentialTestModel()
		if err := setAWSCredentialState(&data, fmAWSCredential{ID: "id-1", AccessKey: accessKey}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if data.AccessKey.ValueString() != "AKIAEXAMPLE" {
			t.Fatalf("access key %q: expected existing state preserved, got %q", accessKey, data.AccessKey.ValueString())
		}
		if data.Name.ValueString() != "cred-a" {
			t.Fatalf("expected existing name preserved, got %q", data.Name.ValueString())
		}
		if !data.SecretKey.IsNull() {
			t.Fatal("expected secret_key to be null in state")
		}
	}

	data := validAWSCredentialTestModel()
	if err := setAWSCredentialState(&data, fmAWSCredential{ID: "id-1", Name: "renamed", AccessKey: "AKIANEW"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if data.AccessKey.ValueString() != "AKIANEW" || data.Name.ValueString() != "renamed" {
		t.Fatalf("expected remote values to be refreshed, got name=%q access_key=%q", data.Name.ValueString(), data.AccessKey.ValueString())
	}
}

func TestReadCredentialResponses(t *testing.T) {
	const rawID = "6ab36144eec2a060b7f39712"
	byIDPath := "/" + awsCredentialsBasePath + "/" + rawID
	listPath := "/" + awsCredentialsBasePath

	tests := []struct {
		name         string
		byIDStatus   int
		byIDBody     string
		listBody     string
		wantID       string
		wantFromList bool
		wantErrCode  int
		wantErr      bool
	}{
		{
			name:       "valid",
			byIDStatus: http.StatusOK,
			byIDBody:   `{"awsCredential":{"id":"` + rawID + `","name":"c","accessKey":"AKIA"}}`,
			wantID:     rawID,
		},
		{
			name:       "masked",
			byIDStatus: http.StatusOK,
			byIDBody:   `{"awsCredential":{"id":"` + rawID + `","name":"c","accessKey":"****"}}`,
			wantID:     rawID,
		},
		{
			name:         "empty but still listed",
			byIDStatus:   http.StatusOK,
			byIDBody:     `{ }`,
			listBody:     `{"awsCredentials":[{"id":"` + rawID + `","name":"c","accessKey":"AKIA"}]}`,
			wantID:       rawID,
			wantFromList: true,
		},
		{
			name:        "empty and not listed",
			byIDStatus:  http.StatusOK,
			byIDBody:    `{ }`,
			listBody:    `{"awsCredentials":[{"id":"other"}]}`,
			wantErrCode: fmclient.ObjectNotFound,
		},
		{
			name:       "empty and list fails",
			byIDStatus: http.StatusOK,
			byIDBody:   `{}`,
			wantErr:    true,
		},
		{
			name:        "not found",
			byIDStatus:  http.StatusNotFound,
			byIDBody:    `{"message":"not found"}`,
			wantErrCode: fmclient.ObjectNotFound,
		},
		{
			name:        "server error",
			byIDStatus:  http.StatusInternalServerError,
			byIDBody:    `{"message":"boom"}`,
			wantErrCode: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch {
				case strings.Contains(req.URL.Path, "/terraform/version/"):
					_, _ = w.Write([]byte(`{"compatible":true}`))
				case req.URL.Path == byIDPath:
					w.WriteHeader(tt.byIDStatus)
					_, _ = w.Write([]byte(tt.byIDBody))
				case req.URL.Path == listPath && tt.listBody != "":
					_, _ = w.Write([]byte(tt.listBody))
				default:
					w.WriteHeader(http.StatusInternalServerError)
				}
			}))
			defer srv.Close()

			client, err := fmclient.NewFmClient(context.Background(), "token", strings.TrimPrefix(srv.URL, "https://"), true, "v6.15.3")
			if err != nil {
				t.Fatalf("unable to create FM client: %v", err)
			}
			r := &AWSCredential{fmClient: client}

			got, fromList, err := r.readCredential(context.Background(), rawID)
			if tt.wantErr {
				var fmErr *fmclient.FMErrors
				if !errors.Is(err, errAWSCredentialEmptyResponse) || (errors.As(err, &fmErr) && fmErr.ErrorCode() == fmclient.ObjectNotFound) {
					t.Fatalf("expected empty-response error that is not treated as not-found, got %v", err)
				}
				return
			}
			if tt.wantErrCode != 0 {
				var fmErr *fmclient.FMErrors
				if !errors.As(err, &fmErr) || fmErr.ErrorCode() != tt.wantErrCode {
					t.Fatalf("expected FM error code %d, got %v", tt.wantErrCode, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ID != tt.wantID || fromList != tt.wantFromList {
				t.Fatalf("got id=%q fromList=%v, want id=%q fromList=%v", got.ID, fromList, tt.wantID, tt.wantFromList)
			}
		})
	}
}
