package webadmin

import (
	"net/http"

	"wydgo/internal/control"
)

// eventSource returns the event controls of the channel in the request. A
// request without a channel uses the channel that hosts the panel.
func eventSource[S any](h *Handler, w http.ResponseWriter, r *http.Request, local S, pick func(control.EventSources) S) (S, bool) {
	if !r.URL.Query().Has("channel") {
		return local, true
	}
	if channel, valid := staffNPCChannel(r); valid && h.cfg.EventChannel != nil {
		if source := h.cfg.EventChannel(channel); source != nil {
			return pick(source), true
		}
	}
	writeError(w, 400, "invalid_channel")
	return local, false
}
