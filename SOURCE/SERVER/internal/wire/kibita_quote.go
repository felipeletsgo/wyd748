package wire

import (
	"encoding/binary"
	"errors"
)

// Coordinated v1 Kibita quote (0xE76) and one-time confirmation (0xE77).
const (
	KibitaQuoteVersion uint16 = 1
	KibitaQuoteSize           = 48
	KibitaConfirmSize         = 36
)

// Action 2 was the one-hour Soul. Do not reuse its number.
const (
	KibitaActionCitizenship uint8 = 1
	KibitaActionPermSoul    uint8 = 3
	KibitaActionReset       uint8 = 4
	KibitaActionSefirot     uint8 = 5
)

type KibitaQuoteData struct {
	ID           uint16
	Version      uint16
	Action       uint8
	Flags        uint8
	NPCID        uint16
	ItemIndex    uint16
	GoldCost     uint32
	ItemCount    uint32
	BenefitParam uint32
	Token        [16]byte
}

type KibitaConfirmData struct {
	ID     uint16
	Action uint8
	NPCID  uint16
	Token  [16]byte
}

func validKibitaAction(action uint8) bool {
	return action == KibitaActionCitizenship || action >= KibitaActionPermSoul && action <= KibitaActionSefirot
}

func KibitaQuote(id uint16, q KibitaQuoteData) []byte {
	b := Build(OpKibitaQuote, id, KibitaQuoteSize)
	binary.LittleEndian.PutUint16(b[12:14], KibitaQuoteVersion)
	b[14] = q.Action
	b[15] = q.Flags
	binary.LittleEndian.PutUint16(b[16:18], q.NPCID)
	binary.LittleEndian.PutUint16(b[18:20], q.ItemIndex)
	binary.LittleEndian.PutUint32(b[20:24], q.GoldCost)
	binary.LittleEndian.PutUint32(b[24:28], q.ItemCount)
	binary.LittleEndian.PutUint32(b[28:32], q.BenefitParam)
	copy(b[32:48], q.Token[:])
	return b
}

func ParseKibitaQuote(b []byte) (KibitaQuoteData, error) {
	var r KibitaQuoteData
	if len(b) != KibitaQuoteSize {
		return r, errors.New("kibita quote size")
	}
	h := ParseHeader(b)
	version := binary.LittleEndian.Uint16(b[12:14])
	action := b[14]
	flags := b[15]
	npcID := binary.LittleEndian.Uint16(b[16:18])
	itemIndex := binary.LittleEndian.Uint16(b[18:20])
	goldCost := binary.LittleEndian.Uint32(b[20:24])
	itemCount := binary.LittleEndian.Uint32(b[24:28])
	benefitParam := binary.LittleEndian.Uint32(b[28:32])
	var token [16]byte
	copy(token[:], b[32:48])
	if h.Size != KibitaQuoteSize || h.Type != OpKibitaQuote || version != KibitaQuoteVersion ||
		!validKibitaAction(action) || flags != 0 || npcID == 0 || token == ([16]byte{}) {
		return r, errors.New("kibita quote envelope")
	}
	switch action {
	case KibitaActionReset:
		if goldCost != 0 || benefitParam == 0 || benefitParam > 400 ||
			!((itemIndex == 3336 && itemCount == 1) || (itemIndex == 697 && itemCount == 30)) {
			return r, errors.New("attribute reset quote")
		}
	case KibitaActionSefirot:
		if itemIndex != 1744 || itemCount != 8 || goldCost == 0 || benefitParam < 1760 || benefitParam > 1763 {
			return r, errors.New("Sefirot quote")
		}
	case KibitaActionCitizenship:
		if itemIndex != 0 || itemCount != 0 || benefitParam == 0 {
			return r, errors.New("kibita citizenship quote")
		}
	case KibitaActionPermSoul:
		if itemIndex == 0 || itemCount == 0 || goldCost != 0 || benefitParam == 0 {
			return r, errors.New("kibita soul quote")
		}
	}
	r = KibitaQuoteData{
		ID:           h.ID,
		Version:      version,
		Action:       action,
		Flags:        flags,
		NPCID:        npcID,
		ItemIndex:    itemIndex,
		GoldCost:     goldCost,
		ItemCount:    itemCount,
		BenefitParam: benefitParam,
		Token:        token,
	}
	return r, nil
}

func KibitaConfirm(id uint16, action uint8, npcID uint16, token [16]byte) []byte {
	b := Build(OpKibitaConfirm, id, KibitaConfirmSize)
	binary.LittleEndian.PutUint16(b[12:14], KibitaQuoteVersion)
	b[14] = action
	b[15] = 0
	binary.LittleEndian.PutUint16(b[16:18], npcID)
	binary.LittleEndian.PutUint16(b[18:20], 0)
	copy(b[20:36], token[:])
	return b
}

func ParseKibitaConfirm(b []byte) (KibitaConfirmData, error) {
	var r KibitaConfirmData
	if len(b) != KibitaConfirmSize {
		return r, errors.New("kibita confirm size")
	}
	h := ParseHeader(b)
	version := binary.LittleEndian.Uint16(b[12:14])
	action := b[14]
	reserved := b[15]
	npcID := binary.LittleEndian.Uint16(b[16:18])
	reserved2 := binary.LittleEndian.Uint16(b[18:20])
	var token [16]byte
	copy(token[:], b[20:36])
	if h.Size != KibitaConfirmSize || h.Type != OpKibitaConfirm || version != KibitaQuoteVersion ||
		!validKibitaAction(action) || reserved != 0 || npcID == 0 || reserved2 != 0 || token == ([16]byte{}) {
		return r, errors.New("kibita confirm envelope")
	}
	r = KibitaConfirmData{
		ID:     h.ID,
		Action: action,
		NPCID:  npcID,
		Token:  token,
	}
	return r, nil
}
