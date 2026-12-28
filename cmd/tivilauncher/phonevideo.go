package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"tivilauncher/internal/video"
)

// PhoneVideo is what a phone shows of the video that plays: nothing of where its file is.
type PhoneVideo struct {
	Title string `json:"title"`
	// Position is that of the answer: the clocks of the phone and the PC need not agree.
	Position  float64       `json:"position"` // in seconds
	Duration  float64       `json:"duration"` // 0 while unknown
	Paused    bool          `json:"paused"`
	Loading   bool          `json:"loading"`
	Speed     float64       `json:"speed"`
	Audio     int           `json:"audio"`    // ID of the track, 0 for none
	Subtitle  int           `json:"subtitle"` // the same
	Audios    []video.Track `json:"audios"`   // never null
	Subtitles []video.Track `json:"subtitles"`
	Previous  bool          `json:"previous"`
	Next      bool          `json:"next"`
	// App is the open application that plays it, to place or close it.
	App string `json:"app"`
}

func phoneVideo(p video.Playing, now time.Time) PhoneVideo {
	return PhoneVideo{
		Title: p.Title, Position: p.Now(now), Duration: p.Duration,
		Paused: p.Paused, Loading: p.Loading, Speed: p.Speed,
		Audio: p.Audio, Subtitle: p.Subtitle,
		Audios: append([]video.Track{}, p.Audios...), Subtitles: append([]video.Track{}, p.Subtitles...),
		Previous: p.Previous, Next: p.Next,
		App: videoID,
	}
}

// videoOrders are those that a phone may give. None opens a file.
var videoOrders = []video.Do{
	video.Toggle, video.Play, video.Pause, video.Seek, video.Skip,
	video.Next, video.Previous, video.Audio, video.Subtitle, video.Speed,
}

// videoOrder reads {do, value} of a phone. Anything else, such as a path, is refused.
func videoOrder(argument json.RawMessage) (video.Order, error) {
	var asked struct {
		Do    video.Do `json:"do"`
		Value float64  `json:"value"`
	}
	decoder := json.NewDecoder(bytes.NewReader(argument))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&asked); err != nil {
		return video.Order{}, err
	}
	if !slices.Contains(videoOrders, asked.Do) {
		return video.Order{}, errNotForPhones
	}
	order := video.Order{Do: asked.Do, Value: asked.Value}
	if err := order.Validate(); err != nil {
		return video.Order{}, errors.Join(errNotForPhones, err)
	}
	return order, nil
}
