package game

// Scene publication under output pressure (DOCS/server/server-correction-plan.md,
// W3/D3). A full view refresh can create hundreds of entities at once. Each
// optional creation queues its complete sequence on the receiver. When room
// runs out, the entity stays unpublished and the next tick tries again.
// Removals and updates use the required packet path.

// sceneQueueReserve keeps a quarter of the queue for control and gameplay
// packets. The dense-arrival probe showed one tick of ordinary traffic can
// add about 30 packets to a crowded receiver.
func sceneQueueReserve(capacity int) int {
	return max(capacity/4, 1)
}

// sceneRoom skips packet construction when the receiver has too few slots.
// queueSceneCreation checks the final packet count and byte budget together.
func (w *World) sceneRoom(p *Player, count int) bool {
	if p == nil || p.Session == nil || p.Session.IsClosed() {
		return false
	}
	if p.Session.QueueFree()-sceneQueueReserve(p.Session.QueueCapacity()) >= count {
		return true
	}
	markSceneIncomplete(p)
	return false
}

func (w *World) queueSceneCreation(p *Player, packets ...[]byte) bool {
	if p.Session.TrySendOptional(sceneQueueReserve(p.Session.QueueCapacity()), packets...) {
		return true
	}
	if !p.Session.IsClosed() {
		markSceneIncomplete(p)
	}
	return false
}

func markSceneIncomplete(p *Player) {
	if !p.sceneIncomplete {
		p.sceneIncomplete = true
		metricSceneDeferred.Add(1)
	}
}

// continueIncompleteScenes repeats one full view refresh per waiting player.
// The refresh recomputes the desired set, so a teleport, runtime change or
// disconnect drops obsolete creations without losing any removal.
func (w *World) continueIncompleteScenes() {
	for _, p := range w.players {
		if p == nil || !p.sceneIncomplete {
			continue
		}
		p.sceneIncomplete = false
		if p.InWorld && p.Session != nil && !p.Session.IsClosed() {
			w.refreshPlayerVisibility(p)
		}
	}
}
