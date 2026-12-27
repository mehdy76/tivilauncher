package files

import (
	"path/filepath"
	"strings"
)

// Kind is what a file holds, as its name tells. The page chooses its icon by it, and
// what OK does.
type Kind string

// Kinds of entries.
const (
	Folder   Kind = "folder"
	Picture  Kind = "picture"
	Video    Kind = "video"
	Music    Kind = "music"
	Subtitle Kind = "subtitle"
	Document Kind = "document"
	Archive  Kind = "archive"
	Program  Kind = "program"
	Other    Kind = "other"
)

var kinds = make(map[string]Kind)

func init() {
	for kind, extensions := range map[Kind]string{
		Picture:  "jpg jpeg png webp gif bmp heic heif avif tif tiff svg raw cr2 cr3 nef arw dng jxl",
		Video:    "mkv mp4 m4v avi mov webm ts m2ts mts mpg mpeg wmv flv vob ogv 3gp",
		Music:    "mp3 flac m4a aac ogg oga opus wav wma aiff alac ape",
		Subtitle: "srt ass ssa sub vtt idx",
		Document: "pdf doc docx odt rtf txt md xls xlsx ods csv ppt pptx odp epub nfo log",
		Archive:  "zip 7z rar tar gz bz2 xz iso cab",
		Program:  "exe msi bat cmd ps1 com scr appx msix lnk url",
	} {
		for _, extension := range strings.Fields(extensions) {
			kinds["."+extension] = kind
		}
	}
}

func kindOf(name string) Kind {
	if kind, ok := kinds[strings.ToLower(filepath.Ext(name))]; ok {
		return kind
	}
	return Other
}
