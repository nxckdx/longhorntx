package cli

import "golang.org/x/sys/unix"

func isNFS(s *unix.Statfs_t) bool { return s.Type == unix.NFS_SUPER_MAGIC }
