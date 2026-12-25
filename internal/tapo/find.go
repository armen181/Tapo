package tapo

import (
	"fmt"
	"strings"
)

// FindCamera picks one camera by id, name, slug, or a unique part of its
// name (all case-insensitive). Non-camera devices never match.
func FindCamera(devices []Device, query string) (Device, error) {
	var cams []Device
	for _, d := range devices {
		if d.IsCamera() {
			cams = append(cams, d)
		}
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return Device{}, fmt.Errorf("no camera given; cameras: %s", names(cams))
	}
	for _, match := range []func(Device) bool{
		func(d Device) bool { return strings.EqualFold(d.DeviceID, q) },
		func(d Device) bool { return strings.EqualFold(d.Name(), q) },
		func(d Device) bool { return d.Slug() == slugify(q) },
	} {
		for _, d := range cams {
			if match(d) {
				return d, nil
			}
		}
	}
	var hits []Device
	lq := strings.ToLower(q)
	for _, d := range cams {
		if strings.Contains(strings.ToLower(d.Name()), lq) {
			hits = append(hits, d)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], nil
	case 0:
		return Device{}, fmt.Errorf("no camera matches %q; cameras: %s", q, names(cams))
	default:
		return Device{}, fmt.Errorf("%q matches several cameras: %s", q, names(hits))
	}
}

func names(ds []Device) string {
	if len(ds) == 0 {
		return "(none)"
	}
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.Name()
	}
	return strings.Join(out, ", ")
}
