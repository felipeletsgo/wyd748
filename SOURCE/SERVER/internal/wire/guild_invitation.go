package wire

import "encoding/binary"

// Guild invitation v1 (0xE7C), EXTENSAO_COORDENADA. The server prompts the
// invited player; the client answers with the first 24 bytes of the prompt.
const (
	OpGuildInvitation         = 0xE7C
	GuildInvitationPromptSize = 56
	GuildInvitationReplySize  = 24

	guildInvitationVersion = 1
)

const (
	GuildInvitationPrompt uint8 = iota
	GuildInvitationAccept
	GuildInvitationRefuse
	GuildInvitationBusy
)

// GuildInvitation builds the prompt. Names use 16 bytes and end with a zero.
func GuildInvitation(recruiterID uint16, invitation uint64, guild, recruiter string) []byte {
	b := Build(OpGuildInvitation, SceneField, GuildInvitationPromptSize)
	b[12], b[13] = guildInvitationVersion, GuildInvitationPrompt
	binary.LittleEndian.PutUint16(b[14:], recruiterID)
	binary.LittleEndian.PutUint64(b[16:], invitation)
	copy(b[24:39], guild)
	copy(b[40:55], recruiter)
	return b
}

// ParseGuildInvitationReply returns the answer and the invitation it answers.
func ParseGuildInvitationReply(b []byte) (answer uint8, recruiterID uint16, invitation uint64, ok bool) {
	if len(b) != GuildInvitationReplySize || b[12] != guildInvitationVersion ||
		b[13] < GuildInvitationAccept || b[13] > GuildInvitationBusy {
		return 0, 0, 0, false
	}
	return b[13], binary.LittleEndian.Uint16(b[14:]), binary.LittleEndian.Uint64(b[16:]), true
}
