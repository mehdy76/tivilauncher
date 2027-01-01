package noise

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The animated emojis of Google (Noto, CC BY 4.0). Only the name of an emoji is sent.
const pictures = "https://fonts.gstatic.com/s/e/notoemoji/latest/"

const maxPicture = 4 << 20

// Picture is the animated one of an emoji.
type Picture struct {
	Emoji string
	Data  []byte // a WebP, or nil when there is none
}

// Animated finds the picture of the first emoji that has one. Without any, or without a
// network, it is the first emoji alone.
func (r Recipe) Animated(ctx context.Context, client *http.Client) (Picture, error) {
	return r.animated(ctx, client, pictures)
}

func (r Recipe) animated(ctx context.Context, client *http.Client, from string) (Picture, error) {
	if len(r.Emojis) == 0 {
		return Picture{Emoji: "🔊"}, nil
	}
	for _, emoji := range r.Emojis {
		name := code(emoji)
		// Some are named without what asks for colours, and some with it.
		names := []string{name}
		if short := strings.TrimSuffix(name, "_fe0f"); short != name {
			names = append(names, short)
		} else if !strings.Contains(name, "_") {
			names = append(names, name+"_fe0f")
		}
		for _, name := range names {
			data, err := fetch(ctx, client, from+name+"/512.webp")
			if err != nil {
				return Picture{Emoji: r.Emojis[0]}, err
			}
			if data != nil {
				return Picture{emoji, data}, nil
			}
		}
	}
	return Picture{Emoji: r.Emojis[0]}, nil
}

// fetch returns nil when there is no such picture.
func fetch(ctx context.Context, client *http.Client, address string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("picture: status %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxPicture+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPicture || http.DetectContentType(data) != "image/webp" {
		return nil, fmt.Errorf("picture: not one")
	}
	return data, nil
}
