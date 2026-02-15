package ton

import "testing"

func TestDetectNetworkByAddress(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		expected Network
	}{
		{
			name:     "Mainnet bounceable",
			address:  "EQD__________________________________________0vo",
			expected: NetworkMainnet,
		},
		{
			name:     "Mainnet non-bounceable",
			address:  "UQD__________________________________________0vo",
			expected: NetworkMainnet,
		},
		{
			name:     "Testnet bounceable",
			address:  "kQD__________________________________________0vo",
			expected: NetworkTestnet,
		},
		{
			name:     "Testnet non-bounceable",
			address:  "0QD__________________________________________0vo",
			expected: NetworkTestnet,
		},
		{
			name:     "Raw format mainnet workchain 0",
			address:  "0:ca6e321c1234567890abcdef1234567890abcdef1234567890abcdef1234567890",
			expected: NetworkUnknown, // Can't determine from raw format alone
		},
		{
			name:     "Raw format testnet workchain -1",
			address:  "-1:ca6e321c1234567890abcdef1234567890abcdef1234567890abcdef1234567890",
			expected: NetworkUnknown, // Can't determine from raw format alone
		},
		{
			name:     "Empty address",
			address:  "",
			expected: NetworkUnknown,
		},
		{
			name:     "Unknown format",
			address:  "XQD__________________________________________0vo",
			expected: NetworkUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DetectNetworkByAddress(tt.address)
			if result != tt.expected {
				t.Errorf("DetectNetworkByAddress(%q) = %v, want %v", tt.address, result, tt.expected)
			}
		})
	}
}

func TestIsMainnet(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		expected bool
	}{
		{
			name:     "Mainnet bounceable",
			address:  "EQD__________________________________________0vo",
			expected: true,
		},
		{
			name:     "Mainnet non-bounceable",
			address:  "UQD__________________________________________0vo",
			expected: true,
		},
		{
			name:     "Testnet bounceable",
			address:  "kQD__________________________________________0vo",
			expected: false,
		},
		{
			name:     "Testnet non-bounceable",
			address:  "0QD__________________________________________0vo",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsMainnet(tt.address)
			if result != tt.expected {
				t.Errorf("IsMainnet(%q) = %v, want %v", tt.address, result, tt.expected)
			}
		})
	}
}

func TestIsTestnet(t *testing.T) {
	tests := []struct {
		name     string
		address  string
		expected bool
	}{
		{
			name:     "Mainnet bounceable",
			address:  "EQD__________________________________________0vo",
			expected: false,
		},
		{
			name:     "Mainnet non-bounceable",
			address:  "UQD__________________________________________0vo",
			expected: false,
		},
		{
			name:     "Testnet bounceable",
			address:  "kQD__________________________________________0vo",
			expected: true,
		},
		{
			name:     "Testnet non-bounceable",
			address:  "0QD__________________________________________0vo",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsTestnet(tt.address)
			if result != tt.expected {
				t.Errorf("IsTestnet(%q) = %v, want %v", tt.address, result, tt.expected)
			}
		})
	}
}
