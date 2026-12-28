package webview

import "errors"

// Extend runs the extension of a folder, which holds its manifest.json, in all the pages
// that open from then on, and removes the others: the data folder may keep those of the
// last times. done comes once, and pages work whatever it says.
func (v *View) Extend(folder string, done func(error)) {
	if v.chrome != nil && v.chrome.snap {
		// The confinement hides our folder. A copy where a snap can read could be changed by
		// any program of the user, and an extension sees all that pages show.
		done(errors.New("no extension in the Chromium of a snap"))
		return
	}
	go func() {
		var added struct {
			ID string `json:"id"`
		}
		err := v.peer.call("", "Extensions.loadUnpacked", params{"path": folder}, &added)
		if err != nil {
			err = errors.Join(errors.New("the extension does not start"), err)
		}
		// One of another folder must not run in its place.
		done(errors.Join(err, v.keepOnly(added.ID)))
	}()
}

// keepOnly removes the extensions other than the one that has this identifier.
func (v *View) keepOnly(id string) error {
	var got struct {
		Extensions []struct {
			ID string `json:"id"`
		} `json:"extensions"`
	}
	if err := v.peer.call("", "Extensions.getExtensions", params{}, &got); err != nil {
		return err
	}
	var errs []error
	for _, extension := range got.Extensions {
		if extension.ID != id {
			errs = append(errs, v.peer.call("", "Extensions.uninstall", params{"id": extension.ID}, nil))
		}
	}
	return errors.Join(errs...)
}
