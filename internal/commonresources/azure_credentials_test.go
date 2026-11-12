package commonresources

import "testing"

func TestExtractAzureCredentialID(t *testing.T) {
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
			name:     "nested azureCredential id",
			payload:  `{"azureCredential":{"id":"cred-2"}}`,
			expected: "cred-2",
		},
		{
			name:     "single list element id",
			payload:  `{"azureCredentials":[{"id":"cred-3"}]}`,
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
			got := extractAzureCredentialID([]byte(tt.payload))
			if got != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestNormalizeAzureCredentialID(t *testing.T) {
	raw, err := normalizeAzureCredentialID("azureCredential::azure::abc-123")
	if err != nil {
		t.Fatalf("unexpected error for typed id: %v", err)
	}
	if raw != "abc-123" {
		t.Fatalf("expected abc-123, got %q", raw)
	}

	raw, err = normalizeAzureCredentialID("raw-id")
	if err != nil {
		t.Fatalf("unexpected error for raw id: %v", err)
	}
	if raw != "raw-id" {
		t.Fatalf("expected raw-id, got %q", raw)
	}
}

func TestSetAzureCredentialStateSecretIsNotPersisted(t *testing.T) {
	data := &AzureCredentialModel{}

	err := setAzureCredentialState(data, fmAzureCredential{
		ID:                  "xyz-123",
		Name:                "credential-1",
		AzureEnvironment:    "Azure",
		ApplicationClientID: "client-1",
		TenantID:            "tenant-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if data.ID.ValueString() != "azureCredential::azure::xyz-123" {
		t.Fatalf("unexpected typed id: %q", data.ID.ValueString())
	}
	if !data.ApplicationSecretKey.IsNull() {
		t.Fatalf("expected application_secret_key to be null in state")
	}
	if data.Name.ValueString() != "credential-1" {
		t.Fatalf("unexpected name: %q", data.Name.ValueString())
	}
}

func TestValidateUniqueAzureCredentialNameAgainstMatches(t *testing.T) {
	tests := []struct {
		name        string
		credential   string
		currentRawID string
		matching     []fmAzureCredential
		wantErr      string
	}{
		{
			name:        "create with unique name",
			credential:   "CRED12",
			currentRawID: "",
			matching:     nil,
			wantErr:      "",
		},
		{
			name:        "create with duplicate name",
			credential:   "CRED12",
			currentRawID: "",
			matching:     []fmAzureCredential{{ID: "1", Name: "CRED12"}},
			wantErr:      "credential name {CRED12} exists",
		},
		{
			name:        "update same credential only",
			credential:   "CRED12",
			currentRawID: "1",
			matching:     []fmAzureCredential{{ID: "1", Name: "CRED12"}},
			wantErr:      "",
		},
		{
			name:        "update collides with another credential",
			credential:   "CRED12",
			currentRawID: "1",
			matching:     []fmAzureCredential{{ID: "1", Name: "CRED12"}, {ID: "2", Name: "CRED12"}},
			wantErr:      "credential name {CRED12} exists",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateUniqueAzureCredentialNameAgainstMatches(tt.credential, tt.currentRawID, tt.matching)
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
