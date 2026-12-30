package control

// EventSources groups the event controls that one game channel owns.
type EventSources interface {
	GlobalDropSource
	QuizSource
	BossesSource
	OXEventSource
	ColosseumSource
}
