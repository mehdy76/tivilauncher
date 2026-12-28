package photos

import "os"

func linkFolder(link, to string) error { return os.Symlink(to, link) }
