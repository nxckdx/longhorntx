package copytree

import (
	"os"

	"golang.org/x/sys/unix"
)

// errNoAttr: macOS says ENOATTR where Linux says ENODATA.
const errNoAttr = unix.ENOATTR

// dropCache: macOS has no fadvise; F_NOCACHE turns caching off for further
// reads of the file, so a verify reads what is on the disk.
func dropCache(f *os.File) { _, _ = unix.FcntlInt(f.Fd(), unix.F_NOCACHE, 1) }
