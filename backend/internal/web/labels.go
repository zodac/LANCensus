package web

import (
	"net/http"

	"github.com/zodac/LANCensus/internal/store"
)

func (a *API) addDeviceType(r *http.Request) (int, any, error) {
	var body struct {
		Name   string `json:"name"`
		Icon   string `json:"icon"`
		Colour string `json:"colour"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	deviceType, err := a.Store.AddDeviceType(r.Context(), body.Name, body.Icon, body.Colour)
	if err == nil {
		logAction(r, "Added a label", "kind", store.DeviceTypeKind, "id", deviceType.ID, "name", deviceType.Name)
	}
	return http.StatusCreated, deviceType, err
}

func (a *API) editDeviceType(r *http.Request, id int64) (int, any, error) {
	var body struct {
		Name   *string `json:"name"`
		Icon   *string `json:"icon"`
		Colour *string `json:"colour"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	deviceType, err := a.Store.UpdateDeviceType(r.Context(), id, body.Name, body.Icon, body.Colour)
	if err == nil {
		logAction(r, "Edited a label", "kind", store.DeviceTypeKind, "id", id, "name", deviceType.Name)
	}
	return http.StatusOK, deviceType, err
}

func (a *API) listLabels(kind store.LabelKind) endpoint {
	return func(r *http.Request) (int, any, error) {
		labels, err := a.Store.Labels(r.Context(), kind)
		return http.StatusOK, labels, err
	}
}

func (a *API) addLabel(kind store.LabelKind) endpoint {
	return func(r *http.Request) (int, any, error) {
		var body struct {
			Name   string `json:"name"`
			Colour string `json:"colour"`
		}
		if err := readJSON(r, &body); err != nil {
			return 0, nil, err
		}
		label, err := a.Store.AddLabel(r.Context(), kind, body.Name, body.Colour)
		if err == nil {
			logAction(r, "Added a label", "kind", kind, "id", label.ID, "name", label.Name)
		}
		return http.StatusCreated, label, err
	}
}

func (a *API) editLabel(kind store.LabelKind) func(*http.Request, int64) (int, any, error) {
	return func(r *http.Request, id int64) (int, any, error) {
		var body struct {
			Name   *string `json:"name"`
			Colour *string `json:"colour"`
		}
		if err := readJSON(r, &body); err != nil {
			return 0, nil, err
		}
		label, err := a.Store.UpdateLabel(r.Context(), kind, id, body.Name, body.Colour)
		if err == nil {
			logAction(r, "Edited a label", "kind", kind, "id", id, "name", label.Name)
		}
		return http.StatusOK, label, err
	}
}

func (a *API) deleteLabel(kind store.LabelKind) func(*http.Request, int64) (int, any, error) {
	return func(r *http.Request, id int64) (int, any, error) {
		name, err := a.Store.DeleteLabel(r.Context(), kind, id)
		if err == nil {
			logAction(r, "Deleted a label", "kind", kind, "id", id, "name", name)
		}
		return http.StatusNoContent, nil, err
	}
}
