package photos

import (
	"io/fs"
	"syscall"
)

// Attributes of the files that OneDrive and the like keep online.
const (
	attributeOffline = 0x1000
	attributeRecall  = 0x400000
)

// attributes tells what only Windows knows of an entry that is not a folder for Go.
func attributes(info fs.FileInfo) (junction, cloud bool) {
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return false, false
	}
	if data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return true, false
	}
	return false, data.FileAttributes&(attributeOffline|attributeRecall) != 0
}
