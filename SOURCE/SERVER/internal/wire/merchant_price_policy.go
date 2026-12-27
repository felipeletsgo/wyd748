package wire

import "encoding/binary"

// Merchant pricing policy, EXTENSAO_COORDENADA v1 (0xE78).
// Server-to-client snapshot binding a visible merchant ID to its pricing policy
// and city tax rate independently of the merchant's display label.
const (
	OpMerchantPricePolicy      = 0xE78
	MerchantPricePolicySize    = 20
	MerchantPricePolicyVersion = 1

	MerchantPricePolicyStandard       byte = 0
	MerchantPricePolicyHellGateDionys byte = 1
	// The price words of the shop list hold honor. Sales to the merchant pay gold.
	MerchantPricePolicyHonor         byte = 2
	MerchantPricePolicyMax           byte = MerchantPricePolicyHonor
	MerchantPricePolicyMaxTaxRate    byte = 100
	MerchantPricePolicyMinMerchantID      = 1000
)

type MerchantPricePolicyState struct {
	Version    uint16
	MerchantID uint16
	Policy     byte
	TaxRate    byte
}

func MerchantPricePolicy(merchantID uint16, policy, taxRate byte) []byte {
	b := Build(OpMerchantPricePolicy, SceneField, MerchantPricePolicySize)
	putU16(b, 12, MerchantPricePolicyVersion)
	putU16(b, 14, merchantID)
	b[16] = policy
	b[17] = taxRate
	return b
}

func ParseMerchantPricePolicy(pkt []byte) (MerchantPricePolicyState, bool) {
	if len(pkt) != MerchantPricePolicySize {
		return MerchantPricePolicyState{}, false
	}
	h := ParseHeader(pkt)
	version := binary.LittleEndian.Uint16(pkt[12:14])
	merchantID := binary.LittleEndian.Uint16(pkt[14:16])
	policy := pkt[16]
	taxRate := pkt[17]
	reserved := binary.LittleEndian.Uint16(pkt[18:20])
	if h.Size != MerchantPricePolicySize || h.Type != OpMerchantPricePolicy ||
		h.ID != SceneField || version != MerchantPricePolicyVersion ||
		merchantID < MerchantPricePolicyMinMerchantID ||
		policy > MerchantPricePolicyMax || taxRate > MerchantPricePolicyMaxTaxRate ||
		reserved != 0 {
		return MerchantPricePolicyState{}, false
	}
	return MerchantPricePolicyState{
		Version:    version,
		MerchantID: merchantID,
		Policy:     policy,
		TaxRate:    taxRate,
	}, true
}
