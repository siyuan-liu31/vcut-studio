package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// The library contains ordinary, portable grade files. default.json stores
// only the selected name. No reference paths, cache IDs or input media.
type styleLibrary string
type styleSelection struct {
	Name string `json:"name"`
}

func colorStyles() styleLibrary { return styleLibrary(filepath.Join(root(), "styles")) }

func validStyleName(name string) bool {
	if name == "" || len(name) > 180 || strings.TrimSpace(name) != name || strings.EqualFold(name, "default") || !filepath.IsLocal(name) {
		return false
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && !strings.ContainsRune(" -_·", r) {
			return false
		}
	}
	return !strings.HasPrefix(name, "-")
}
func (lib styleLibrary) path(name string) string { return filepath.Join(string(lib), name+".json") }
func (lib styleLibrary) selected() (string, error) {
	path := lib.path("default")
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	invalid := fmt.Errorf("风格库 default.json 无效，请检查 %s", path)
	if !st.Mode().IsRegular() || st.Size() > 1024 {
		return "", invalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var sel styleSelection
	if json.Unmarshal(data, &sel) != nil || !validStyleName(sel.Name) {
		return "", invalid
	}
	return sel.Name, nil
}

func (lib styleLibrary) read(name string) (colorGrade, *adaptiveRecipe, error) {
	if !validStyleName(name) {
		return colorGrade{}, nil, fmt.Errorf("无效风格名 %q", name)
	}
	path := lib.path(name)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return colorGrade{}, nil, fmt.Errorf("找不到风格 %q，请用 vcut color style list 检查", name)
	}
	g, r, err := readRecipe(path)
	if err != nil {
		return g, nil, fmt.Errorf("读取风格 %q 失败，%w", name, err)
	}
	return g, r, nil
}

func describeStyle(name string, g colorGrade, r *adaptiveRecipe) M {
	m := M{"name": name, "version": g.Version, "strength": g.Strength}
	if r != nil {
		m["version"], m["candidates"] = r.Version, len(r.Reference)
		if r.Style != nil {
			m["stage"] = r.Style.Stage
		}
		if r.Vision != nil {
			m["vision"] = r.Vision.Mode
		}
	}
	return m
}

func (lib styleLibrary) resolve(name string, skip bool, report M) (colorGrade, *adaptiveRecipe, error) {
	from := "named"
	if skip {
		from = "bypass"
	} else if name == "" {
		var err error
		name, err = lib.selected()
		if err != nil {
			return colorGrade{}, nil, err
		}
		from = "default"
		if name == "" {
			from = "original"
		}
	}
	report["styleSource"] = from
	if name == "" {
		return neutralGrade(), nil, nil
	}
	g, r, err := lib.read(name)
	if err != nil {
		return g, nil, err
	}
	report["styleName"] = name
	return g, r, nil
}

func (lib styleLibrary) setDefault(name string) error {
	data, err := json.MarshalIndent(styleSelection{name}, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(string(lib), ".selection-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), lib.path("default"))
}

// Save from a validated grade or directly from a reference. No target is
// needed because target motion and per-frame grades never enter the library.
func (lib styleLibrary) save(name string, args []string, report M) error {
	fs := flag.NewFlagSet("style save", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o colorOptions
	fs.StringVar(&o.grade, "grade", "", "")
	fs.StringVar(&o.ref, "reference", "", "")
	fs.StringVar(&o.vision, "vision", "", "")
	fs.StringVar(&o.rotate, "ref-rotate", "", "")
	fs.StringVar(&o.interval, "ref-range", "", "")
	fs.IntVar(&o.stage, "stage", 0, "")
	fs.BoolVar(&o.run, "run", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || (o.grade == "") == (o.ref == "") {
		return fmt.Errorf("style save 需要 --grade 参数文件或 --reference 参考片")
	}
	invalid := false
	fs.Visit(func(f *flag.Flag) {
		if f.Value.String() == "" || f.Name == "stage" && o.stage == 0 || o.grade != "" && f.Name != "grade" && f.Name != "run" {
			invalid = true
		}
	})
	if o.vision != "" && !contains("full semantic", o.vision) {
		return fmt.Errorf("--vision 支持 full 或 semantic")
	}
	if o.rotate != "" && (o.vision == "" || !contains("cw ccw", o.rotate)) {
		return fmt.Errorf("--ref-rotate 需要 --vision，方向为 ccw 或 cw")
	}
	if invalid || o.stage < 0 || o.stage > 2 {
		return fmt.Errorf("请检查参考选段、阶段、视觉模式和方向参数")
	}
	path := lib.path(name)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("风格 %q 已存在或不可访问，未覆盖", name)
	}
	var g colorGrade
	var r *adaptiveRecipe
	var err error
	if o.grade != "" {
		g, r, err = readRecipe(o.grade)
	} else {
		ref, e := openColorSource(o.ref, o.interval, true)
		if e != nil {
			return e
		}
		var summary M
		r, summary, err = ref.buildReference(o)
		report["reference"] = summary
		if err == nil {
			g.Strength = r.Strength
		}
	}
	if err != nil {
		return err
	}
	var recipe any = g
	if r != nil {
		if err = r.validate(); err != nil {
			return err
		}
		recipe = r
	}
	report["style"] = describeStyle(name, g, r)
	report["path"] = path
	report["state"] = "dry_run"
	if !o.run {
		return nil
	}
	raw, err := json.MarshalIndent(recipe, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(string(lib), 0700); err != nil {
		return err
	}
	if err = writeColorFile(path, raw); err != nil {
		return err
	}
	report["state"] = "saved"
	return nil
}

func (lib styleLibrary) command(args []string) (M, error) {
	if len(args) == 0 {
		args = []string{"list"}
	}
	op := args[0]
	report := M{"operation": "color style " + op, "directory": string(lib), "sent": false}
	if op == "save" {
		if len(args) < 2 || !validStyleName(args[1]) {
			return nil, fmt.Errorf("需要风格名，可用中英文、数字、空格、短横线、下划线或间隔号，保留名 default 不可用")
		}
		if err := lib.save(args[1], args[2:], report); err != nil {
			return nil, err
		}
		return report, nil
	}
	current, selectionErr := lib.selected()
	if selectionErr != nil {
		if op != "list" && op != "clear-default" {
			return nil, selectionErr
		}
		report["defaultError"] = selectionErr.Error()
	}
	var err error
	report["default"] = current
	if op == "list" && len(args) == 1 {
		entries, err := os.ReadDir(string(lib))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		items := []M{}
		for _, file := range entries {
			name, ok := strings.CutSuffix(file.Name(), ".json")
			if !ok || !validStyleName(name) {
				continue
			}
			g, r, e := lib.read(name)
			detail := M{"name": name}
			if e != nil {
				detail["error"] = e.Error()
			} else {
				detail = describeStyle(name, g, r)
			}
			detail["path"] = lib.path(name)
			items = append(items, detail)
		}
		report["styles"] = items
		return report, nil
	}
	if op == "default" && len(args) == 1 {
		return report, nil
	}
	run := args[len(args)-1] == "--run"
	if run {
		args = args[:len(args)-1]
	}
	report["state"] = "dry_run"
	switch {
	case op == "clear-default" && len(args) == 1:
		if run && selectionErr != nil {
			// Never discard an unreadable selection or follow a link. Keep a
			// recoverable copy in the same directory on explicit reset.
			path := lib.path("default")
			st, e := os.Lstat(path)
			if e != nil || !st.Mode().IsRegular() {
				return nil, selectionErr
			}
			backup := filepath.Join(string(lib), ".default-"+uid()+".bak")
			if e = os.Link(path, backup); e != nil {
				return nil, e
			}
			report["backup"] = backup
			err = os.Remove(path)
		} else if run && current != "" {
			err = os.Remove(lib.path("default"))
		}
		if run {
			report["default"] = ""
		}
	case (op == "default" || op == "remove") && len(args) == 2:
		name := args[1]
		g, r, e := lib.read(name)
		if e != nil {
			return nil, e
		}
		report["style"] = describeStyle(name, g, r)
		if op == "default" {
			if run {
				err = lib.setDefault(name)
				report["default"] = name
			}
		} else {
			if strings.EqualFold(name, current) {
				return nil, fmt.Errorf("请先切换或清除默认风格")
			}
			if run {
				err = os.Remove(lib.path(name))
			}
		}
	default:
		return nil, fmt.Errorf("见 vcut help color 的 style 用法")
	}
	if err != nil {
		return nil, err
	}
	if run {
		report["state"] = "saved"
	}
	return report, nil
}
