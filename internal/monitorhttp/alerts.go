package monitorhttp

import (
	"net/http"
	"strconv"

	"github.com/bikojii/metrics-alerting/internal/monitor"
)

func (a API) createRule(w http.ResponseWriter, r *http.Request) {
	var rule monitor.Rule
	if err := decode(w, r, &rule); err != nil {
		a.respond(w, nil, err)
		return
	}
	if rule.ID != 0 {
		a.respond(w, nil, monitor.ErrInvalid)
		return
	}
	created, err := a.service.CreateRule(r.Context(), rule)
	if err != nil {
		a.respond(w, nil, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (a API) rules(w http.ResponseWriter, r *http.Request) {
	rules, err := a.service.Rules(r.Context())
	a.respond(w, rules, err)
}

func (a API) alerts(w http.ResponseWriter, r *http.Request) {
	var active bool
	if query := r.URL.Query(); query.Has("active") {
		var err error
		active, err = strconv.ParseBool(query.Get("active"))
		if err != nil {
			a.respond(w, nil, monitor.ErrInvalid)
			return
		}
	}
	alerts, err := a.service.Alerts(r.Context(), active)
	a.respond(w, alerts, err)
}
