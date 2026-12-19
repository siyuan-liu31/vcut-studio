package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func indexFixture(t *testing.T) (string, string) {
	t.Helper()
	t.Setenv("VCUT_INDEX_DIR", filepath.Join(t.TempDir(), "indexes"))
	t.Setenv("VCUT_MANJIAN_HOME", "")
	t.Setenv("MANJIAN_ROOT", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	file, e := indexFile("default")
	if e != nil {
		t.Fatal(e)
	}
	return t.TempDir(), file
}
func fixtureFile(t *testing.T, p, contents string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(contents), 0600); e != nil {
		t.Fatal(e)
	}
}
func libraryFor(t *testing.T, f string) localLibrary {
	t.Helper()
	db, e := loadLibrary(f)
	if e != nil {
		t.Fatal(e)
	}
	return db
}
func results(t *testing.T, db localLibrary, args ...string) []M {
	t.Helper()
	q, e := parseLocal(args)
	if e != nil {
		t.Fatal(e)
	}
	out, e := db.search(q)
	if e != nil {
		t.Fatal(e)
	}
	return out["items"].([]M)
}
func TestNativeOffline(t *testing.T) {
	dir, file := indexFixture(t)
	t.Setenv("PATH", t.TempDir())
	path := filepath.Join(dir, "旅 拍", "海边", "IMG_0042.MP4")
	fixtureFile(t, path, "content")
	fixtureFile(t, filepath.Join(dir, ".hidden", "secret.mp4"), "ignored")
	fixtureFile(t, filepath.Join(dir, "skip.txt"), "ignored")
	if cli([]string{"index", dir, "--dry-run"}) != 0 {
		t.Fatal("dry run")
	}
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Fatal("dry run wrote files")
	}
	if cli([]string{"index", dir, "--profile", "vlog"}) != 0 {
		t.Fatal("index")
	}
	db := libraryFor(t, file)
	if len(db.Clips) != 1 || len(results(t, db, "beach", "img")) != 1 {
		t.Fatal(db)
	}
	if !useLocal(nil) || cli([]string{"find", "海边"}) != 0 || cli([]string{"deps", "local"}) != 0 {
		t.Fatal("fresh install")
	}
	if indexCommand([]string{"--refresh", "--visual"}) != 9 {
		t.Fatal("dependency")
	}
	if libraryFor(t, file).Visual {
		t.Fatal("changed index after unsuccessful refresh")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "content" {
		t.Fatal("source modified")
	}
}
func TestIndexIsolation(t *testing.T) {
	dir, file := indexFixture(t)
	home := t.TempDir()
	t.Setenv("VCUT_MANJIAN_HOME", home)
	fixtureFile(t, filepath.Join(home, "素材清单.csv"), "original")
	if useLocal([]string{"回头"}) || !useLocal([]string{"--index", "default"}) || useLocal([]string{"--source", "quark", "test"}) {
		t.Fatal("routing")
	}
	if cli([]string{"find", "--index", "default", "--source", "quark", "test"}) != 2 {
		t.Fatal("mixed sources")
	}
	if indexCommand([]string{dir}) != 0 {
		t.Fatal("index")
	}
	b, _ := os.ReadFile(file)
	if indexCommand([]string{t.TempDir(), "--refresh"}) != 13 || indexCommand([]string{dir}) != 13 {
		t.Fatal("root changed")
	}
	after, _ := os.ReadFile(file)
	if !bytes.Equal(b, after) {
		t.Fatal("failed update changed index")
	}
	for _, name := range []string{"..", "/etc", "A", "../demo", "a/b", "a\\b", ""} {
		if _, e := indexFile(name); e == nil {
			t.Fatal(name)
		}
	}
	fixtureFile(t, file, "damaged")
	if indexCommand([]string{dir}) != 13 {
		t.Fatal("corrupt index overwritten")
	}
	if b, _ := os.ReadFile(file); string(b) != "damaged" {
		t.Fatal("corrupt file changed")
	}
}
func TestIncrementalAndTags(t *testing.T) {
	dir, file := indexFixture(t)
	a := filepath.Join(dir, "a.mov")
	fixtureFile(t, a, "a")
	words := filepath.Join(dir, "keywords.json")
	fixtureFile(t, words, `{"咖啡":["coffee","拿铁"]}`)
	if indexCommand([]string{dir, "--profile", "@" + words}) != 0 {
		t.Fatal("build")
	}
	db := libraryFor(t, file)
	id := db.Clips[0].ID
	if tagCommand([]string{id, "--add", "拿铁", "产品"}) != 0 {
		t.Fatal("tag")
	}
	if e := os.Remove(words); e != nil {
		t.Fatal(e)
	}
	fixtureFile(t, filepath.Join(dir, "b.mp4"), "b")
	db = libraryFor(t, file)
	delta, e := db.scan()
	if e != nil || delta["reused"] != 1 || delta["added"] != 1 {
		t.Fatal(delta, e)
	}
	if indexCommand([]string{"--refresh"}) != 0 {
		t.Fatal("refresh")
	}
	db = libraryFor(t, file)
	if len(results(t, db, "coffee", "产品")) != 1 || len(results(t, db, "--limit", "1", "--offset", "1")) != 1 {
		t.Fatal("metadata")
	}
	if tagCommand([]string{id, "--remove", "拿铁"}) != 0 || len(results(t, libraryFor(t, file), "coffee")) != 0 {
		t.Fatal("remove")
	}
	fixtureFile(t, a, "changed")
	if len(results(t, db, "--id", id)) != 0 {
		t.Fatal("stale result")
	}
	if e = os.Remove(filepath.Join(dir, "b.mp4")); e != nil {
		t.Fatal(e)
	}
	delta, e = db.scan()
	if e != nil || delta["changed"] != 1 || delta["removed"] != 1 {
		t.Fatal(delta, e)
	}
	if e = os.Remove(a); e != nil {
		t.Fatal(e)
	}
	if indexCommand([]string{"--refresh"}) != 13 || len(libraryFor(t, file).Clips) != 2 {
		t.Fatal("empty mount erased index")
	}
}
func TestNoExternalLinks(t *testing.T) {
	dir, file := indexFixture(t)
	external := filepath.Join(t.TempDir(), "external.mp4")
	fixtureFile(t, external, "other")
	if e := os.Symlink(external, filepath.Join(dir, "test.mp4")); e != nil {
		t.Skip(e)
	}
	if indexCommand([]string{dir}) != 0 || len(libraryFor(t, file).Clips) != 0 {
		t.Fatal("followed link")
	}
}
func TestVisualIntegration(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, e := exec.LookPath(bin); e != nil {
			t.Skip(e)
		}
	}
	dir, file := indexFixture(t)
	render := func(args ...string) {
		t.Helper()
		if b, e := exec.Command("ffmpeg", append([]string{"-v", "error", "-nostdin"}, args...)...).CombinedOutput(); e != nil {
			t.Fatalf("%v: %s", e, b)
		}
	}
	for _, colour := range []string{"blue", "red"} {
		render("-f", "lavfi", "-i", "color=c="+colour+":s=96x64:d=1:r=24", "-c:v", "mpeg4", filepath.Join(dir, colour+".mp4"))
	}
	pic := filepath.Join(dir, "still.png")
	render("-i", filepath.Join(dir, "blue.mp4"), "-frames:v", "1", pic)
	if indexCommand([]string{dir, "--visual"}) != 0 {
		t.Fatal("index")
	}
	db := libraryFor(t, file)
	rows := results(t, db, "--similar", pic, "--max-seconds", "2", "--resolution", "96x64")
	if len(rows) != 2 || filepath.Base(str(rows[0]["path"])) != "blue.mp4" || rows[0]["distance"].(float64) >= rows[1]["distance"].(float64) {
		t.Fatal(rows)
	}
	if len(results(t, db, "--similar", str(rows[0]["id"]))) != 1 {
		t.Fatal("self match")
	}
	d, e := db.scan()
	if e != nil || d["reused"] != 2 {
		t.Fatal(d, e)
	}
}
