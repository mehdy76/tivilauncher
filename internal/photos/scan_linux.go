package photos

import "io/fs"

// attributes finds nothing on Linux: a link is always one for Go, and no usual disk
// keeps its files online.
func attributes(fs.FileInfo) (junction, cloud bool) { return false, false }
