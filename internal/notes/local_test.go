package notes

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLocalRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if _, ok, err := ReadLocal(dir); ok || err != nil {
		t.Fatalf("no file: ok=%v err=%v", ok, err)
	}
	if err := WriteLocal(dir, "use node 20"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".dirnote"))
	if string(b) != "use node 20\n" {
		t.Fatalf("file content %q", b)
	}
	if text, ok, err := ReadLocal(dir); !ok || err != nil || text != "use node 20" {
		t.Fatalf("ReadLocal = %q %v %v", text, ok, err)
	}
	if removed, err := RemoveLocal(dir); !removed || err != nil {
		t.Fatalf("RemoveLocal = %v %v", removed, err)
	}
	if removed, err := RemoveLocal(dir); removed || err != nil {
		t.Fatalf("second RemoveLocal = %v %v", removed, err)
	}
}

func TestReadLocalIgnoresOddFiles(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(LocalPath(dir), []byte("\n\n"), 0o644)
		if _, ok, err := ReadLocal(dir); ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		os.Mkdir(LocalPath(dir), 0o755)
		if _, ok, err := ReadLocal(dir); ok || err != nil {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	})
	t.Run("fifo", func(t *testing.T) {
		dir := t.TempDir()
		if err := syscall.Mkfifo(LocalPath(dir), 0o644); err != nil {
			t.Skip("mkfifo:", err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			if _, ok, err := ReadLocal(dir); ok || err != nil {
				t.Errorf("ok=%v err=%v", ok, err)
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("ReadLocal blocked on a FIFO")
		}
	})
	t.Run("too big", func(t *testing.T) {
		dir := t.TempDir()
		os.WriteFile(LocalPath(dir), []byte(strings.Repeat("x", maxLocalSize+1)), 0o644)
		if _, ok, err := ReadLocal(dir); ok || err == nil {
			t.Fatalf("ok=%v err=%v, want an error", ok, err)
		}
	})
}

func TestReadLocalWhenParentIsFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	// file/.dirnote cannot exist: a parent component is a file.
	if text, ok, err := ReadLocal(file); text != "" || ok || err != nil {
		t.Fatalf("ReadLocal = %q ok=%v err=%v", text, ok, err)
	}
}

func TestWriteLocalKeepsMode(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(LocalPath(dir), []byte("old\n"), 0o664)
	os.Chmod(LocalPath(dir), 0o664) // umask may have trimmed it
	if err := WriteLocal(dir, "new"); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(LocalPath(dir))
	if perm := fi.Mode().Perm(); perm != 0o664 {
		t.Fatalf("mode = %o, want 664", perm)
	}
}

func TestCollectBothSources(t *testing.T) {
	dir := tempDir(t)
	st := &Store{Path: "/store.json", Notes: map[string]*Note{}}
	if got, err := Collect(st, dir, Options{}); len(got) != 0 || err != nil {
		t.Fatalf("nothing yet: %v %v", got, err)
	}
	st.Set(dir, "mine", time.Now())
	WriteLocal(dir, "shipped with the repo")
	got, err := Collect(st, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 ||
		got[0].Source != SourceStore || got[0].Text != "mine" || got[0].File != "/store.json" ||
		got[1].Source != SourceLocal || got[1].Text != "shipped with the repo" || got[1].File != LocalPath(dir) {
		t.Fatalf("Collect = %+v", got)
	}
}

func TestReadLocalDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(secret, []byte("PRIVATE KEY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, LocalPath(dir)); err != nil {
		t.Fatal(err)
	}
	text, ok, err := ReadLocal(dir)
	if ok || text != "" || err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("ReadLocal = %q ok=%v err=%v, want a symlink error", text, ok, err)
	}
	if b, _ := os.ReadFile(secret); string(b) != "PRIVATE KEY\n" {
		t.Fatalf("symlink target changed: %q", b)
	}
}

func TestRemoveLocalLeavesDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(LocalPath(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveLocal(dir)
	if removed || err == nil || !strings.Contains(err.Error(), "directory") {
		t.Fatalf("RemoveLocal = %v %v, want a directory error", removed, err)
	}
	if fi, err := os.Lstat(LocalPath(dir)); err != nil || !fi.IsDir() {
		t.Fatalf(".dirnote directory was removed: %v %v", fi, err)
	}
}

func TestRemoveLocalUnlinksSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, LocalPath(dir)); err != nil {
		t.Fatal(err)
	}
	removed, err := RemoveLocal(dir)
	if !removed || err != nil {
		t.Fatalf("RemoveLocal = %v %v", removed, err)
	}
	if _, err := os.Lstat(LocalPath(dir)); !os.IsNotExist(err) {
		t.Fatalf("symlink still there: %v", err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "keep\n" {
		t.Fatalf("link target changed: %q %v", b, err)
	}
}

func TestWriteLocalDoesNotFollowSymlinks(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(t.TempDir(), "bashrc")
	os.WriteFile(victim, []byte("precious\n"), 0o644)
	if err := os.Symlink(victim, LocalPath(dir)); err != nil {
		t.Fatal(err)
	}
	if err := WriteLocal(dir, "note"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "precious\n" {
		t.Fatalf("write went through the .dirnote symlink: %q", b)
	}
	if fi, _ := os.Lstat(LocalPath(dir)); !fi.Mode().IsRegular() {
		t.Fatalf(".dirnote should now be a regular file, is %v", fi.Mode())
	}
}
