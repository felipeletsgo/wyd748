package wire

import "encoding/binary"

// Coordinated admission contract for 7.48.2. See DOCS/login-dispatch.md.
// The prefix identifies the release line independently of the game protocol.
// Revision zero identifies the full client. Later patches raise the minimum.
const (
	AccountLoginSize                  = 116
	ClientProtocolVersion      uint32 = 748
	ClientBuildPrefix          uint32 = 0x07480000
	MinimumClientBuildRevision uint32 = 10
	CurrentClientBuild                = ClientBuildPrefix | MinimumClientBuildRevision
)

// CompatibleClientLogin checks only compiled identity, never credentials.
// The caller must already have validated the opcode and framing envelope.
func CompatibleClientLogin(pkt []byte) bool {
	if len(pkt) != AccountLoginSize {
		return false
	}
	protocol := binary.LittleEndian.Uint32(pkt[40:44])
	build := binary.LittleEndian.Uint32(pkt[44:48])
	return protocol == ClientProtocolVersion && build&0xFFFF0000 == ClientBuildPrefix &&
		build&0xFFFF >= MinimumClientBuildRevision
}
