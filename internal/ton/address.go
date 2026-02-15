package ton

import (
	"strings"
)

// Network represents TON network type
type Network string

const (
	NetworkMainnet Network = "mainnet"
	NetworkTestnet Network = "testnet"
	NetworkUnknown Network = "unknown"
)

// DetectNetworkByAddress determines the network (mainnet or testnet) based on
// the first character of a user-friendly TON address.
//
// According to TEP-0002, the network is encoded in the first byte (flags) of
// the user-friendly address. If bit 0x80 is set, the address is testnet-only.
//
// Mainnet: address starts with E (bounceable) or U (non-bounceable)
// Testnet: address starts with k (bounceable) or 0 (non-bounceable)
//
// Documentation: https://docs.ton.org/foundations/addresses/formats
func DetectNetworkByAddress(address string) Network {
	if address == "" {
		return NetworkUnknown
	}

	// Check if it's a raw format address (e.g., "0:ca6e321c..." or "-1:...")
	// Raw format addresses contain ":" and start with a workchain number
	if strings.Contains(address, ":") {
		// For raw format, we can't reliably determine network from format alone
		// as "0:" means workchain 0 (mainnet), not testnet
		// In this case, we return Unknown and suggest using chain ID or API check
		return NetworkUnknown
	}

	// User-friendly format: network is determined by the first character
	firstChar := address[0]

	switch firstChar {
	case 'E', 'U':
		// Mainnet: E (bounceable) or U (non-bounceable)
		return NetworkMainnet
	case 'k', '0':
		// Testnet: k (bounceable) or 0 (non-bounceable)
		// IMPORTANT: In user-friendly format, "0" (single character) = testnet
		// In raw format, "0:" (workchain 0) = mainnet
		return NetworkTestnet
	default:
		// Unknown format
		return NetworkUnknown
	}
}

// IsMainnet returns true if the address belongs to mainnet
func IsMainnet(address string) bool {
	return DetectNetworkByAddress(address) == NetworkMainnet
}

// IsTestnet returns true if the address belongs to testnet
func IsTestnet(address string) bool {
	return DetectNetworkByAddress(address) == NetworkTestnet
}
