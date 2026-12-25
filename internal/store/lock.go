package store

import (
	"os"
	"syscall"
)

func lock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

func KeepOwner(path string, st os.FileInfo) {
	if o, ok := st.Sys().(*syscall.Stat_t); ok {
		_ = os.Chown(path, int(o.Uid), int(o.Gid))
	}
}
