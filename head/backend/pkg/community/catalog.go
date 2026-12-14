// Package community loads the ENB application catalog and renders the exact
// template revision shown in the deployment dialog.
package community

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

const catalogURL = "https://raw.githubusercontent.com/NodokaQwQ/EasyNetworkBuilder/master/head/backend/pkg/community/catalog.yaml"

//go:embed catalog.yaml
var bundled []byte

type App struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Port        int               `json:"port"`
	Compose     string            `json:"compose"`
	Files       map[string]string `json:"files,omitempty"`
	Images      []string          `json:"images" yaml:"-"`
}

type Catalog struct {
	Schema   int    `json:"schema"`
	Apps     []App  `json:"apps"`
	Revision string `json:"revision" yaml:"-"`
	Source   string `json:"source" yaml:"-"`
}

var (
	projectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	fileName    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,95}$`)
	imageName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]{0,255}$`)
)

func decodeOne(data []byte, dst any) error {
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(dst); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("expected one YAML document")
	}
	return nil
}

// Community apps expose one configurable TCP port. Only declared local files
// and project-scoped Docker volumes are valid mount sources.
func (a *App) validate() error {
	if !projectName.MatchString(a.ID) || a.Name == "" || a.Port < 1 || a.Port > 65535 || len(a.Files) > 8 || len(a.Compose) > 64<<10 || strings.Contains(a.Compose, "$") {
		return errors.New("invalid application metadata")
	}
	var doc struct {
		Services map[string]struct {
			Image   string
			Restart string
			Ports   []string
			Volumes []string
		}
		Volumes map[string]struct{}
	}
	if err := decodeOne([]byte(a.Compose), &doc); err != nil {
		return err
	}
	for name := range doc.Volumes {
		if !projectName.MatchString(name) {
			return errors.New("invalid volume name")
		}
	}
	mounted := map[string]bool{}
	ports := 0
	for name, service := range doc.Services {
		if !projectName.MatchString(name) || !imageName.MatchString(service.Image) {
			return errors.New("invalid service or image")
		}
		a.Images = append(a.Images, service.Image)
		for _, p := range service.Ports {
			target, ok := strings.CutPrefix(p, "{{BIND}}:{{PORT}}:")
			n, err := strconv.ParseUint(target, 10, 16)
			if !ok || err != nil || n == 0 {
				return errors.New("invalid published port")
			}
			ports++
		}
		for _, mount := range service.Volumes {
			src, dest, ok := strings.Cut(mount, ":")
			if !ok || !strings.HasPrefix(dest, "/") {
				return errors.New("invalid mount")
			}
			if _, named := doc.Volumes[src]; named {
				continue
			}
			file, local := strings.CutPrefix(src, "./")
			if !local || !strings.HasSuffix(dest, ":ro") || !fileName.MatchString(file) || file == "compose.yaml" || a.Files[file] == "" {
				return errors.New("expected a read-only template file")
			}
			mounted[file] = true
		}
	}
	if ports != 1 || len(mounted) != len(a.Files) || fileSize(a.Files) > 128<<10 {
		return errors.New("expected one port and matching configuration files")
	}
	sort.Strings(a.Images)
	return nil
}

func fileSize(files map[string]string) int {
	size := 0
	for _, body := range files {
		size += len(body)
	}
	return size
}

func decode(data []byte) (Catalog, error) {
	var c Catalog
	if len(data) > 1<<20 || decodeOne(data, &c) != nil || c.Schema != 1 || len(c.Apps) == 0 || len(c.Apps) > 128 {
		return Catalog{}, errors.New("invalid community catalog")
	}
	seen := map[string]bool{}
	for i := range c.Apps {
		a := &c.Apps[i]
		if seen[a.ID] {
			return Catalog{}, fmt.Errorf("duplicate app %q", a.ID)
		}
		if err := a.validate(); err != nil {
			return Catalog{}, fmt.Errorf("%s: %w", a.ID, err)
		}
		seen[a.ID] = true
	}
	c.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
	return c, nil
}

type feed struct {
	sync.Mutex
	catalog Catalog
	checked time.Time
}

var repository feed

func Fetch(ctx context.Context, refresh bool) (Catalog, error) {
	return repository.load(ctx, catalogURL, refresh)
}

func (f *feed) load(ctx context.Context, address string, refresh bool) (Catalog, error) {
	f.Lock()
	defer f.Unlock()
	if !refresh && time.Since(f.checked) < 10*time.Minute {
		return f.catalog, nil
	}
	client := http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Catalog{}, err
	}
	if resp, err := client.Do(req); err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			if data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20+1)); err == nil {
				if c, err := decode(data); err == nil {
					c.Source = "repository"
					f.catalog, f.checked = c, time.Now()
					return c, nil
				}
			}
		}
	}
	if ctx.Err() != nil {
		return Catalog{}, ctx.Err()
	}
	if f.catalog.Revision == "" {
		c, err := decode(bundled)
		if err != nil {
			return Catalog{}, err
		}
		c.Source = "bundled"
		f.catalog = c
	} else if f.catalog.Source == "repository" {
		f.catalog.Source = "cached"
	}
	f.checked = time.Now()
	return f.catalog, nil
}

type Deployment struct {
	ID       string            `json:"id"`
	Revision string            `json:"revision"`
	Project  string            `json:"project"`
	Bind     string            `json:"bind"`
	Port     int               `json:"port"`
	Files    map[string]string `json:"files"`
}

func (c Catalog) Render(d Deployment) (map[string]any, error) {
	if d.Revision != c.Revision {
		return nil, errors.New("社区清单已更新，请刷新并重新预览模板")
	}
	if !projectName.MatchString(d.Project) || d.Port < 1 || d.Port > 65535 || (d.Bind != "127.0.0.1" && d.Bind != "0.0.0.0") || fileSize(d.Files) > 128<<10 {
		return nil, errors.New("项目名、端口、监听地址或配置大小无效")
	}
	for _, a := range c.Apps {
		if a.ID != d.ID {
			continue
		}
		if len(d.Files) != len(a.Files) {
			return nil, errors.New("配置文件列表不匹配")
		}
		for name := range a.Files {
			if d.Files[name] == "" || strings.ContainsRune(d.Files[name], 0) {
				return nil, errors.New("配置文件缺失或内容无效")
			}
		}
		yamlText := strings.NewReplacer("{{PORT}}", strconv.Itoa(d.Port), "{{BIND}}", d.Bind).Replace(a.Compose)
		return map[string]any{"project": d.Project, "compose": yamlText, "files": d.Files}, nil
	}
	return nil, errors.New("社区应用不存在，请刷新清单")
}
