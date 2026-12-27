package tools

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path"
	"syscall"
)

// errNotAFile is a pipe, a socket or a device: opening one can wait forever for its other end
var errNotAFile = errors.New("not a regular file")

// read is the whole file, refusing what is not one before opening it
func (h handle) read() ([]byte, error) {
	info, err := h.root.Stat(h.name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return nil, errNotAFile
	}
	return h.root.ReadFile(h.name)
}

// replace swaps in the new contents by a rename, so a write that fails halfway leaves the old file whole
func (h handle) replace(data []byte) error {
	old, err := h.root.Lstat(h.name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		if !swappable(old) {
			return h.root.WriteFile(h.name, data, 0o644)
		}
		// a rename needs no right to the file itself, so a read-only one is refused here
		f, err := h.root.OpenFile(h.name, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	temp := path.Join(path.Dir(h.name), ".ykode-"+rand.Text()+".tmp")
	f, err := h.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrPermission) {
		return h.root.WriteFile(h.name, data, 0o644) // a folder that takes no new file still lets this one change
	}
	if err != nil {
		return err
	}
	err = fill(f, data, old)
	if err == nil {
		err = h.root.Rename(temp, h.name)
	}
	if err != nil {
		_ = h.root.Remove(temp) // the write already failed, and that is the error worth telling
	}
	return err
}

// fill writes and closes the new file, on disk before it takes the old one's name and with its mode
func fill(f *os.File, data []byte, old fs.FileInfo) error {
	_, err := f.Write(data)
	if err == nil && old != nil {
		// some folders hand a new file their own group, which the old one did not have
		if err = f.Chown(-1, os.Getegid()); err == nil {
			err = f.Chmod(old.Mode())
		}
	}
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// swappable says a rename loses nothing: a link, a second name or another owner would not survive one
func swappable(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.Mode().IsRegular() && stat.Nlink == 1 &&
		int(stat.Uid) == os.Geteuid() && int(stat.Gid) == os.Getegid()
}
