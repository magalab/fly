package subscription

import "testing"

func TestParseInstallURL(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantURL  string
		wantName string
		wantOK   bool
	}{
		{
			name:     "clash install-config with name",
			raw:      "clash://install-config?url=https%3A%2F%2Fsub.example.com%2Fapi%2Fv1%3Ftoken%3Dabc&name=My+Airport",
			wantURL:  "https://sub.example.com/api/v1?token=abc",
			wantName: "My Airport",
			wantOK:   true,
		},
		{
			name:     "fly install-config without name",
			raw:      "fly://install-config?url=https%3A%2F%2Fnode.example.org%2Fclash.yaml",
			wantURL:  "https://node.example.org/clash.yaml",
			wantName: "node.example.org",
			wantOK:   true,
		},
		{
			name:     "direct https URL",
			raw:      "https://example.com/sub.yaml",
			wantURL:  "https://example.com/sub.yaml",
			wantName: "example.com",
			wantOK:   true,
		},
		{
			name:   "reject non-http target",
			raw:    "clash://install-config?url=file%3A%2F%2F%2Fetc%2Fpasswd",
			wantOK: false,
		},
		{
			name:   "reject missing url",
			raw:    "clash://install-config?name=empty",
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotURL, gotName, ok := ParseInstallURL(tc.raw)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if gotURL != tc.wantURL {
				t.Fatalf("url = %q, want %q", gotURL, tc.wantURL)
			}
			if gotName != tc.wantName {
				t.Fatalf("name = %q, want %q", gotName, tc.wantName)
			}
		})
	}
}
