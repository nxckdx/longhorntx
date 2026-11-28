package cli

import "golang.org/x/sys/unix"

func isNFS(s *unix.Statfs_t) bool {
	n := make([]byte, 0, len(s.Fstypename))
	for _, c := range s.Fstypename {
		if c == 0 {
			break
		}
		n = append(n, byte(c))
	}
	return string(n) == "nfs"
}
