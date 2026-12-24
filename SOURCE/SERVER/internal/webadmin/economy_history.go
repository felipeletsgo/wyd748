package webadmin

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/control"
)

// economyHistory searches the item and gold history. It never changes it.
func (h *Handler) economyHistory(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.staffGate(w, r, "economy.history", h.cfg.EconomyHistory != nil, "economy_unavailable", control.EconomyReadCapability)
	if !ok {
		return
	}
	q := r.URL.Query()
	query := control.EconomyQuery{ItemUID: strings.ToLower(q.Get("item")), Account: strings.ToLower(q.Get("account")), Limit: 50}
	valid := true
	// A wrong name must not start a wider search.
	for name, values := range q {
		valid = valid && len(values) == 1 && slices.Contains([]string{"item", "account", "before", "limit", "from", "to"}, name)
	}
	if v := q.Get("before"); v != "" {
		var err error
		query.Before, err = strconv.ParseInt(v, 10, 64)
		valid = valid && err == nil && query.Before > 0
	}
	if v := q.Get("limit"); v != "" {
		var err error
		query.Limit, err = strconv.Atoi(v)
		valid = valid && err == nil
	}
	for name, target := range map[string]*time.Time{"from": &query.From, "to": &query.To} {
		if v := q.Get(name); v != "" {
			at, err := time.Parse(time.RFC3339, v)
			valid = valid && err == nil && !at.IsZero()
			*target = at
		}
	}
	if !valid || !query.Valid() {
		writeError(w, 400, "invalid_query")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := h.cfg.EconomyHistory.ListEconomyEvents(ctx, query)
	if err != nil {
		h.audit(r, "economy.history", s.Actor, "unavailable")
		writeError(w, 503, "economy_unavailable")
		return
	}
	h.audit(r, "economy.history", s.Actor, "read", "target_account", query.Account, "item", query.ItemUID)
	if h.cfg.ItemName != nil {
		for i := range page.Entries {
			if id := page.Entries[i].ItemID; id != 0 {
				page.Entries[i].ItemName = strings.ReplaceAll(h.cfg.ItemName(id), "_", " ")
			}
		}
	}
	writeJSON(w, 200, page)
}

// economyTotals pages the sums of the events that the history cut removed.
func (h *Handler) economyTotals(w http.ResponseWriter, r *http.Request) {
	s, _, ok := h.staffGate(w, r, "economy.totals", h.cfg.EconomyHistory != nil, "economy_unavailable", control.EconomyReadCapability)
	if !ok {
		return
	}
	q := r.URL.Query()
	query, valid := control.EconomyTotalsQuery{Account: strings.ToLower(q.Get("account")), Limit: 50}, true
	for name, values := range q {
		valid = valid && len(values) == 1 && slices.Contains([]string{"account", "offset", "limit"}, name)
	}
	for name, target := range map[string]*int{"offset": &query.Offset, "limit": &query.Limit} {
		if v := q.Get(name); v != "" {
			var err error
			*target, err = strconv.Atoi(v)
			valid = valid && err == nil
		}
	}
	if !valid || !query.Valid() {
		writeError(w, 400, "invalid_query")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	page, err := h.cfg.EconomyHistory.ListEconomyTotals(ctx, query)
	if err != nil {
		h.audit(r, "economy.totals", s.Actor, "unavailable")
		writeError(w, 503, "economy_unavailable")
		return
	}
	h.audit(r, "economy.totals", s.Actor, "read", "target_account", query.Account)
	if h.cfg.ItemName != nil {
		for i := range page.Entries {
			if id := page.Entries[i].ItemID; id != 0 {
				page.Entries[i].ItemName = strings.ReplaceAll(h.cfg.ItemName(id), "_", " ")
			}
		}
	}
	writeJSON(w, 200, page)
}
