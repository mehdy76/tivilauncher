package webview

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

const (
	// iconWorld is where the script below runs, out of reach of the page.
	iconWorld = "tivilauncher-icon"
	// iconSide is the size of the image kept, in pixels.
	iconSide = 64
	// iconTries is how many of the images that a page names are looked at.
	iconTries = 3
)

// iconList gives the images that the page names, those of a good size first.
const iconList = `[...document.querySelectorAll('link[rel~="icon" i], link[rel="apple-touch-icon" i]')]
  .filter((link) => /^https?:/.test(link.href) && !/svg/i.test(link.type + link.href))
  .map((link) => ({ address: link.href, side: parseInt(link.sizes?.value) || 16 }))
  .sort((a, b) => Math.abs(a.side - 64) - Math.abs(b.side - 64))
  .map((icon) => icon.address).slice(0, 8)`

// Icon gives the PNG image of the site, or nothing.
func (v *View) Icon(done func([]byte)) {
	go func() {
		image, _ := v.icon() // a site without one is a usual thing
		v.peer.work.add(func() { done(image) })
	}()
}

func (v *View) icon() ([]byte, error) {
	page, err := url.Parse(v.Address())
	if err != nil || page.Scheme != "https" && page.Scheme != "http" {
		return nil, err
	}
	var tree struct {
		Tree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := v.peer.call(v.guard, "Page.getFrameTree", params{}, &tree); err != nil {
		return nil, err
	}
	frame := tree.Tree.Frame.ID
	var world struct {
		ID int64 `json:"executionContextId"`
	}
	if err := v.peer.call(v.guard, "Page.createIsolatedWorld", params{"frameId": frame, "worldName": iconWorld}, &world); err != nil {
		return nil, err
	}
	var addresses []string
	if err := v.evaluate(world.ID, iconList, &addresses); err != nil {
		return nil, err
	}
	addresses = append(addresses[:min(len(addresses), iconTries)], page.Scheme+"://"+page.Host+"/favicon.ico")
	var errs []error
	for _, address := range slices.Compact(addresses) {
		image, err := v.fetchIcon(frame, world.ID, address)
		if err == nil {
			return image, nil
		}
		errs = append(errs, err)
	}
	return nil, errors.Join(errs...)
}

// fetchIcon gets an image as the page would, and makes a PNG of it there: Chromium reads
// all the formats, away from this program.
func (v *View) fetchIcon(frame string, world int64, address string) ([]byte, error) {
	if !strings.HasPrefix(address, "http://") && !strings.HasPrefix(address, "https://") {
		return nil, errors.New("not an address of the web")
	}
	if v.events.Request != nil && v.events.Request(address) {
		return nil, errors.New("a blocked address")
	}
	var got struct {
		Resource struct {
			Success bool   `json:"success"`
			Stream  string `json:"stream"`
		} `json:"resource"`
	}
	if err := v.peer.call(v.guard, "Network.loadNetworkResource", params{
		"frameId": frame, "url": address, "options": params{"disableCache": false, "includeCredentials": false},
	}, &got); err != nil {
		return nil, err
	}
	if got.Resource.Stream == "" {
		return nil, errors.New("no image")
	}
	data, err := v.read(got.Resource.Stream)
	if err != nil || !got.Resource.Success || len(data) == 0 {
		return nil, errors.Join(errors.New("no image"), err)
	}
	text, err := json.Marshal(base64.StdEncoding.EncodeToString(data))
	if err != nil {
		return nil, err
	}
	const convert = `.then(async (blob) => {
  const image = await createImageBitmap(blob);
  const canvas = new OffscreenCanvas(SIDE, SIDE), scale = Math.min(SIDE / image.width, SIDE / image.height);
  const width = image.width * scale, height = image.height * scale;
  canvas.getContext("2d").drawImage(image, (SIDE - width) / 2, (SIDE - height) / 2, width, height);
  const bytes = new Uint8Array(await (await canvas.convertToBlob()).arrayBuffer());
  return btoa(bytes.reduce((all, byte) => all + String.fromCharCode(byte), ""));
})`
	var drawn string
	expression := "Promise.resolve(new Blob([Uint8Array.from(atob(" + string(text) + "), (c) => c.charCodeAt(0))]))" + strings.ReplaceAll(convert, "SIDE", strconv.Itoa(iconSide))
	if err := v.evaluate(world, expression, &drawn); err != nil {
		return nil, err
	}
	image, err := base64.StdEncoding.DecodeString(drawn)
	if err != nil {
		return nil, err
	}
	// It went through the process of the page.
	if size, err := png.DecodeConfig(bytes.NewReader(image)); err != nil || len(image) > maxIcon || size.Width != iconSide || size.Height != iconSide {
		return nil, errors.New("not the image asked for")
	}
	return image, nil
}

// read empties a stream of the browser, unless it holds too much.
func (v *View) read(stream string) ([]byte, error) {
	defer v.peer.send(v.guard, "IO.close", params{"handle": stream}, nil)
	var all []byte
	for {
		var part struct {
			Data    string `json:"data"`
			Encoded bool   `json:"base64Encoded"`
			Ended   bool   `json:"eof"`
		}
		if err := v.peer.call(v.guard, "IO.read", params{"handle": stream, "size": 1 << 16}, &part); err != nil {
			return nil, err
		}
		data := []byte(part.Data)
		if part.Encoded {
			var err error
			if data, err = base64.StdEncoding.DecodeString(part.Data); err != nil {
				return nil, err
			}
		}
		if all = append(all, data...); len(all) > maxIcon {
			return nil, errors.New("too large an image")
		}
		if part.Ended {
			return all, nil
		}
	}
}

func (v *View) evaluate(world int64, expression string, out any) error {
	var got struct {
		Result struct {
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		Exception *struct {
			Text string `json:"text"`
		} `json:"exceptionDetails"`
	}
	if err := v.peer.call(v.guard, "Runtime.evaluate", params{
		"expression": expression, "contextId": world, "returnByValue": true, "awaitPromise": true,
	}, &got); err != nil {
		return err
	}
	if got.Exception != nil {
		return errors.New(got.Exception.Text)
	}
	return json.Unmarshal(got.Result.Value, out)
}
