package copytree

import (
	"os"

	"golang.org/x/sys/unix"
)

// errNoAttr: what getxattr returns for an attribute a file does not have.
const errNoAttr = unix.ENODATA

// dropCache drops the file's clean pages from the page cache, so a verify
// reads what is on the disk.
func dropCache(f *os.File) { _ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED) }
