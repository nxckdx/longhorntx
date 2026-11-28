// Package copytree copies a directory tree with everything a filesystem
// copy must keep for an application not to notice: modes (incl. setuid),
// owners, timestamps, hard links, symlinks, device files and FIFOs,
// extended attributes (incl. POSIX ACLs and capabilities), and holes in
// sparse files. It is what `lhtx copy` runs inside the copy pod of a
// shrink, so no foreign rsync image is needed. It runs on Linux (the copy
// pod) and macOS (platform_*.go).
package copytree

// Stats counts what was copied.
type Stats struct {
	Dirs      int64 `json:"dirs"`
	Files     int64 `json:"files"`
	Symlinks  int64 `json:"symlinks"`
	Hardlinks int64 `json:"hardlinks"`
	Special   int64 `json:"special"`
	Bytes     int64 `json:"bytes"` // file content read (holes not counted)
	Xattrs    int64 `json:"xattrs"`
	// XattrsSkipped: attributes the target refused (SELinux labels under a
	// context= mount, trusted.* without CAP_SYS_ADMIN) – see Skipped.
	XattrsSkipped int64    `json:"xattrsSkipped,omitempty"`
	Skipped       []string `json:"skipped,omitempty"` // first few, "path: attr: error"
	// Dirty: entries a live copy could not take consistently (changed or
	// vanished while copying) – the final pass copies them.
	Dirty int64 `json:"dirty,omitempty"`
	// Removed: entries the final pass deleted (gone from the source).
	Removed int64 `json:"removed,omitempty"`
	// Unchanged: entries the final pass kept from the pre-copy.
	Unchanged int64 `json:"unchanged,omitempty"`
}
